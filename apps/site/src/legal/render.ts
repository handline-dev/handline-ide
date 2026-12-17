import { Marked, type Tokens } from 'marked';

/** A heading's id from its words, so a link such as #services-your-app-talks-to lands on it. */
export function slug(text: string): string {
  return text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '');
}

/** Each cell carries its column's name, which a phone shows once the row stacks; `widths` are percent per table. */
export function renderLegal(text: string, widths: number[][]): string {
  let table = 0;
  const marked = new Marked({
    renderer: {
      heading({ tokens, depth, text: words }: Tokens.Heading) {
        return `<h${depth} id="${slug(words)}">${this.parser.parseInline(tokens)}</h${depth}>\n`;
      },
      paragraph({ tokens, text: words }: Tokens.Paragraph) {
        const effective = words.startsWith('Effective ') ? ' class="effective"' : '';
        return `<p${effective}>${this.parser.parseInline(tokens)}</p>\n`;
      },
      table({ header, rows }: Tokens.Table) {
        const share = widths[table++] ?? [];
        const cols = header.map((_, i) => (share[i] ? `<col style="width:${share[i]}%">` : '<col>')).join('');
        const head = header.map((c) => `<th>${this.parser.parseInline(c.tokens)}</th>`).join('');
        const body = rows
          .map((row) => {
            const cells = row.map(
              (c, i) =>
                `<td data-label="${(header[i]?.text ?? '').replace(/&/g, '&amp;').replace(/"/g, '&quot;')}">${this.parser.parseInline(c.tokens)}</td>`,
            );
            return `<tr>${cells.join('')}</tr>`;
          })
          .join('\n');
        return `<table><colgroup>${cols}</colgroup><thead><tr>${head}</tr></thead><tbody>${body}</tbody></table>\n`;
      },
    },
  });
  return marked.parse(text, { async: false });
}
