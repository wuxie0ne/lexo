"""python3 pack.py ecdict.csv cmudict.dict > core.tsv.gz"""
import csv, gzip, re, sys

phones = {}
for line in open(sys.argv[2]):
    word, _, value = line.strip().partition(" ")
    phones[word] = value.partition("#")[0].strip()
words = {}
for row in csv.DictReader(open(sys.argv[1], encoding="utf-8-sig")):
    word = row["word"]
    key = word.lower()
    if not word.isascii() or not re.fullmatch("[a-z]+(?:[- '][a-z]+){0,3}", key) or not row["translation"]:
        continue
    rank = min(int(row[k] or 0) or 999999 for k in ("frq", "bnc"))
    if rank > 40000 and not row["tag"] and word not in ("make sure","figure out","look up","get back to","take care of","follow up","check in","find out","go through","walk through","look forward to","set up","turn out","take place"):
        continue
    meaning = row["translation"].replace(r"\n", "；").replace("\t"," ")[:128]
    # Search by a folded key, retaining the source spelling for display.
    # A capitalized variant must not replace an ordinary lowercase headword.
    if key not in words or word == key or (words[key][1] != key and rank < words[key][0]):
        words[key] = (rank, word, meaning, row["phonetic"], row["exchange"])
with gzip.GzipFile(fileobj=sys.stdout.buffer, mode="wb",mtime=0) as out:
    for w in sorted(words, key=lambda w: words[w][0]):
        out.write(("\t".join([*words[w][1:],phones.get(w,"")])+"\n").encode())
