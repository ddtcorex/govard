import { parseReleaseNotes } from "../modules/release-notes.js";

type Span = { text: string; bold?: boolean; href?: string };

const inline = (spans: Span[]) =>
  spans.map((span, index) => {
    if (span.href) {
      return (
        <a key={index} href={span.href} target="_blank" rel="noreferrer" className="underline text-primary">
          {span.text}
        </a>
      );
    }
    return span.bold ? <strong key={index}>{span.text}</strong> : <span key={index}>{span.text}</span>;
  });

export function ReleaseNotes({ source }: { source: string }) {
  return (
    <>
      {parseReleaseNotes(source).map((block, index) => {
        if (block.type === "list") {
          return (
            <ul key={index} className="list-disc pl-5 my-1">
              {block.items.map((item: Span[], row: number) => (
                <li key={row}>{inline(item)}</li>
              ))}
            </ul>
          );
        }
        return (
          <p key={index} className={block.type === "heading" ? "font-bold mt-2" : "my-1"}>
            {inline(block.spans)}
          </p>
        );
      })}
    </>
  );
}
