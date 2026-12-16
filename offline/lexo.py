"""Optional, loopback-only OPUS-MT / Kokoro service. See offline/README.md."""
import argparse
import json
import os
import re
import shutil
from functools import lru_cache
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

ROOT = Path.home() / ".lexo-models"
PACKS = {"zh-en": "Helsinki-NLP/opus-mt-zh-en", "en-zh": "Helsinki-NLP/opus-mt-en-zh",
         "voice": "hexgrad/Kokoro-82M"}


def download(pack):
    from huggingface_hub import snapshot_download
    files = (["config.json", "kokoro-v1_0.pth", "voices/af_heart.pt"]
             if pack == "voice" else ["*.json", "*.spm", "pytorch_model.bin", "*.safetensors"])
    snapshot_download(PACKS[pack], local_dir=ROOT / pack, allow_patterns=files)


@lru_cache(maxsize=2)
def translator(direction):
    from transformers import MarianMTModel, MarianTokenizer
    path = ROOT / direction
    return (MarianTokenizer.from_pretrained(path, local_files_only=True),
            MarianMTModel.from_pretrained(path, local_files_only=True).eval())


def translate(text):
    direction = "zh-en" if re.search(r"[一-鿿]", text) else "en-zh"
    tokenizer, model = translator(direction)
    inputs = tokenizer([text], return_tensors="pt")
    if inputs.input_ids.shape[1] > 480:
        raise ValueError("text too long")
    ids = model.generate(**inputs, num_beams=1, max_new_tokens=500)
    return tokenizer.decode(ids[0], skip_special_tokens=True)


@lru_cache(maxsize=1)
def speaker():
    from kokoro import KModel, KPipeline
    root = ROOT / "voice"
    model = KModel(config=str(root / "config.json"), model=str(root / "kokoro-v1_0.pth")).eval()
    return KPipeline(lang_code="a", model=model, device="cpu")


def speak(text, speed):
    voice = str(ROOT / "voice/voices/af_heart.pt")
    for _, _, samples in speaker()(text, voice=voice, speed=speed):
        yield (samples.detach().cpu().numpy().clip(-1, 1) * 32767).astype("<i2").tobytes()


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_POST(self):
        if self.headers.get("Origin") or self.headers.get("Host") != "127.0.0.1:18463":
            return self.send_error(403)
        if self.headers.get_content_type() != "application/json":
            return self.send_error(415)
        started = False
        try:
            size = int(self.headers["Content-Length"])
            if not 0 < size <= 65536:
                return self.send_error(413)
            body = json.loads(self.rfile.read(size))
            if self.path == "/v1/chat/completions":
                messages = body["messages"]
                prompt, text = messages[0]["content"], messages[-1]["content"]
                if "Teach English" in prompt:
                    return self.send_error(501)
                if "Reply OK only" in prompt:
                    value = "OK"
                elif "polish English" in prompt and not re.search(r"[一-鿿]", text):
                    value = text
                else:
                    value = translate(text)
                kind = "application/json"
                chunks = [json.dumps({"choices": [{"message": {"content": value}}]}).encode()]
            elif self.path == "/speech":
                kind = "application/octet-stream"
                chunks = speak(body["text"], max(.5, min(2, float(body["rate"] or 1))))
            else:
                return self.send_error(404)
            for chunk in chunks:
                if not started:
                    self.send_response(200)
                    self.send_header("Content-Type", kind)
                    self.end_headers()
                    started = True
                self.wfile.write(chunk)
            if not started:
                self.send_error(422)
        except Exception as exc:
            print(type(exc).__name__, flush=True)
            if not started:
                self.send_error(503)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=["install", "serve", "remove", "list"])
    parser.add_argument("packs", nargs="*")
    args = parser.parse_args()
    if args.action == "serve":
        os.environ["HF_HUB_OFFLINE"] = "1"
        HTTPServer(("127.0.0.1", 18463), Handler).serve_forever()
    for item in args.packs or (PACKS if args.action == "list" else []):
        if item not in PACKS:
            parser.error("unknown pack")
        path = ROOT / item
        if args.action == "install":
            download(item)
        elif args.action == "remove" and path.exists():
            shutil.rmtree(path)
        else:
            print(item, path, path.is_dir())
