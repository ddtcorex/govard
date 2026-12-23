/**
 * A small reader for release notes: headings, lists, bold text and web links.
 * Everything else stays literal text; nothing is ever turned into markup.
 */

const INLINE = /\*\*([^*]+)\*\*|\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)/g;

const spansOf = (text) => {
  const spans = [];
  let from = 0;
  for (const match of text.matchAll(INLINE)) {
    if (match.index > from) spans.push({ text: text.slice(from, match.index) });
    spans.push(match[1] ? { text: match[1], bold: true } : { text: match[2], href: match[3] });
    from = match.index + match[0].length;
  }
  if (from < text.length) spans.push({ text: text.slice(from) });
  return spans;
};

/** @param {unknown} source @returns {any[]} headings, lists and paragraphs */
export function parseReleaseNotes(source) {
  const blocks = [];
  let list = null;
  for (const line of String(source ?? "").split(/\r?\n/)) {
    const item = line.match(/^\s*[-*]\s+(.*)$/);
    if (item) {
      if (!list) {
        list = { type: "list", items: [] };
        blocks.push(list);
      }
      list.items.push(spansOf(item[1]));
      continue;
    }
    list = null;
    const heading = line.match(/^#{1,6}\s+(.*)$/);
    if (heading) {
      blocks.push({ type: "heading", spans: spansOf(heading[1]) });
    } else if (line.trim() !== "") {
      blocks.push({ type: "paragraph", spans: spansOf(line.trim()) });
    }
  }
  return blocks;
}
