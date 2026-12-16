const tokens = (s: string) =>
  s.toLowerCase().match(/[a-z]+/g) ?? ([] as string[]);

// Local alignment. Free ends allow a partial phrase anywhere in the sentence.
function align(seq: string[], target: string[], focus: number) {
  const table = Array.from(
    { length: seq.length + 1 },
    () => new Int32Array(target.length + 1),
  );
  let top = 0,
    x = 0,
    y = 0;
  for (let i = 1; i <= seq.length; i++)
    for (let j = 1; j <= target.length; j++) {
      const a = seq[i - 1],
        b = target[j - 1];
      const score =
        a === b
          ? 6
          : i - 1 === focus && b.startsWith(a)
            ? 5
            : i - 1 === focus &&
                a.length > 1 &&
                (a[0] === b[0] || a.slice(1) === b.slice(1))
              ? 2
              : -4;
      const row = table[i];
      row[j] = Math.max(
        0,
        table[i - 1][j - 1] + score,
        row[j - 1] - 2,
        table[i - 1][j] - 2,
      );
      if (row[j] > top) {
        top = row[j];
        x = i;
        y = j;
      }
    }
  const map = new Map<number, number>();
  while (x && y && table[x][y]) {
    if (table[x][y] === table[x - 1][y] - 2) x--;
    else if (table[x][y] === table[x][y - 1] - 2) y--;
    else map.set(--y, --x);
  }
  return map;
}

export function letters(a: string, b: string) {
  const states = Array<string>(b.length).fill("");
  const d = Array.from({ length: a.length + 1 }, (_, i) =>
    Array.from({ length: b.length + 1 }, (_, j) => i + j),
  );
  for (let i = 1; i <= a.length; i++)
    for (let j = 1; j <= b.length; j++) {
      d[i][j] = Math.min(
        d[i - 1][j] + 1,
        d[i][j - 1] + 1,
        d[i - 1][j - 1] + Number(a[i - 1] !== b[j - 1]),
      );
      if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1])
        d[i][j] = Math.min(d[i][j], d[i - 2][j - 2] + 1);
    }
  let i = a.length,
    j = 0;
  for (let k = 1; k <= b.length; k++) if (d[i][k] <= d[i][j]) j = k;
  while (i && j) {
    if (a[i - 1] === b[j - 1]) {
      states[--j] = "typed";
      i--;
    } else if (
      i > 1 &&
      j > 1 &&
      a[i - 1] === b[j - 2] &&
      a[i - 2] === b[j - 1] &&
      d[i][j] === d[i - 2][j - 2] + 1
    ) {
      states[--j] = "repair";
      states[--j] = "repair";
      i -= 2;
    } else if (d[i][j] === d[i][j - 1] + 1) states[--j] = "repair";
    else if (d[i][j] === d[i - 1][j] + 1) i--;
    else {
      states[--j] = "repair";
      i--;
    }
  }
  return states;
}
export function matches(sentence: string, left: string, right: string) {
  const a = left.match(/[a-z]+$/i)?.[0] ?? "",
    b = right.match(/^[a-z]+/i)?.[0] ?? "";
  const prev = tokens(left.slice(0, left.length - a.length)),
    next = tokens(right.slice(b.length));
  const current = (a + b).toLowerCase(),
    focus = current ? prev.length : -1;
  const seq = [...prev, ...(current ? [current] : []), ...next];
  const words = tokens(sentence),
    map = align(seq, words, focus);
  return words.map((w, j) => {
    const i = map.get(j);
    if (i === focus && w.length <= 48 && current.length <= 48)
      return letters(current, w);
    return i !== undefined && seq[i] === w ? "done" : "";
  });
}
