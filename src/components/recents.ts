export function recentTexts(previous: string[], draft: string, output?: string) {
  const added = [output ?? "", draft].filter(text => text.trim());
  return [...added, ...previous].slice(0, 20);
}

export function filterRecent(texts: string[], query: string) {
  const term = query.trim().toLowerCase();
  return [...new Set(texts)].filter(text => text.toLowerCase().includes(term));
}
