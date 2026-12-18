"""Lexo managed worker. One local JSON request per line, no listening socket."""
import base64
import contextlib
from functools import lru_cache
import json
from pathlib import Path
import sys
import time
import traceback

ROOT = Path(sys.argv[1])


def stage(name):
    # Requests are processed serially. Only the install probes emit diagnostics.
    if probe:
        print(f"{data['task']} +{time.monotonic() - started:.2f}s {name}", file=sys.stderr, flush=True)


@lru_cache(maxsize=2)
def translator(pair):
    import onnxruntime as ort
    import sentencepiece as sp

    stage("加载词表和分词器")
    folder = ROOT / pair
    config = json.loads((folder / "config.json").read_text("utf8"))
    vocab = json.loads((folder / "vocab.json").read_text("utf8"))
    tokenizer = sp.SentencePieceProcessor(model_file=str(folder / "source.spm"))
    opts = ort.SessionOptions()
    opts.intra_op_num_threads = 2
    opts.enable_cpu_mem_arena = False

    def load(name):
        stage(f"加载 {name} 模型")
        return ort.InferenceSession(str(folder / "onnx" / (name + "_model_quantized.onnx")),
                                    opts, providers=["CPUExecutionProvider"])
    return config, vocab, {v: k for k, v in vocab.items()}, tokenizer, load("encoder"), load("decoder")


def repeated_translation(text, output):
    # Short prompts can make Marian repeat a word indefinitely without EOS.
    # Ignore token boundaries, e.g. "▁嗨嗨▁嗨▁嗨". Never shorten a sentence
    # merely because its suffix repeats.
    if len(text.split()) != 1 or len(text) > 32:
        return None
    compact = output.replace("▁", "")
    if len(compact) < 4 or len(compact) % 4:
        return None
    unit = compact[:len(compact) // 4]
    if unit * 4 != compact or not any(c.isalpha() for c in unit):
        return None
    if len(text) % 4 == 0 and text[:len(text) // 4] * 4 == text:
        return None
    # Preserve word boundaries inside the first copy.
    first = output.lstrip("▁")
    count = 0
    for i, char in enumerate(first):
        if char != "▁":
            count += 1
        if count == len(unit):
            return first[:i + 1].replace("▁", " ")


# Marian can start a subtitle-style lyric even for ordinary prose. Mask
# these tokens before decoding, so later words do not depend on a stray note.
NOTES = frozenset("♪♫♬♩")


@lru_cache(maxsize=2)
def note_ids(pair):
    vocab = translator(pair)[1]
    return [idx for piece, idx in vocab.items() if NOTES.intersection(piece)]


@lru_cache(maxsize=2)
def nonword_starts(pair):
    vocab = translator(pair)[1]
    return [idx for piece, idx in vocab.items()
            if not piece.lstrip("▁")[:1].isalnum()]


def translate(pair, text):
    import numpy as np

    config, vocab, words, tokenizer, encoder, decoder = translator(pair)
    blocked = note_ids(pair) if NOTES.isdisjoint(text) else []
    # Plain Han phrases should begin with a word, not a subtitle marker.
    plain = pair == "zh-en" and all("一" <= ch <= "鿿" for ch in text.strip())
    pieces = tokenizer.encode(text, out_type=str)
    if len(pieces) > 480:
        raise ValueError("too long")
    eos = config["eos_token_id"]
    ids = np.array([[vocab.get(p, vocab["<unk>"]) for p in pieces] + [eos]], dtype=np.int64)
    mask = np.ones_like(ids)
    stage("编码输入")
    hidden = encoder.run(["last_hidden_state"], {"input_ids": ids, "attention_mask": mask})[0]
    seq = [config["decoder_start_token_id"]]
    output = ""
    limit = min(500, 24 + 4 * len(pieces))
    for step in range(limit):
        if step % 8 == 0:
            stage(f"生成译文，第 {step + 1}/{limit} 步")
        logits = decoder.run(["logits"], {"input_ids": np.array([seq], dtype=np.int64),
                              "encoder_attention_mask": mask, "encoder_hidden_states": hidden})[0]
        scores = logits[0, -1]
        scores[config["pad_token_id"]] = -np.inf
        scores[blocked] = -np.inf
        if step == 0 and plain:
            scores[nonword_starts(pair)] = -np.inf
        token = int(scores.argmax())
        if token == eos:
            return output.replace("▁", " ").strip()
        seq.append(token)
        output += words[token]
        if len(pieces) <= 4:
            unit = repeated_translation(text, output)
            if unit:
                stage(f"检测到重复输出，第 {step + 1} 步停止")
                return unit
    raise ValueError(f"译文未正常结束，已达到 {limit} 步上限")


@lru_cache(maxsize=1)
def voice():
    from kokoro_onnx import Kokoro
    return Kokoro(str(ROOT / sys.argv[2]), str(ROOT / "voices-v1.0.bin"))


def run(data):
    if data["task"] == "speech":
        stage("加载语音模型")
        model = voice()
        stage("合成语音")
        samples, hz = model.create(data["text"], voice="af_heart", lang="en-us",
                                   speed=max(.5, min(2, data["rate"] or 1)))
        if hz != 24000 or len(samples) > 8 * 1024 * 1024:
            raise ValueError("audio format")
        return {"pcm": base64.b64encode((samples.clip(-1, 1)*32767).astype("<i2")).decode("ascii")}
    return {"text": translate(data["task"], data["text"])}


for line in sys.stdin.buffer:
    probe = False
    try:
        data = json.loads(line)
        probe = data.get("probe", False)
        started = time.monotonic()
        stage("开始自检")
        with contextlib.redirect_stdout(sys.stderr):
            response = run(data)
        stage("完成推理")
    except Exception as error:
        response = {"error": type(error).__name__}
        if probe:
            traceback.print_exc()
            response["error"] += ": " + str(error)
    print(json.dumps(response), flush=True)
