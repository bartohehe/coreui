import { StringStream } from '@codemirror/language';
import { expect, test } from 'vitest';
import { corefileParser } from './language';

/** Returns "style:word" for everything but spaces and plain arguments. */
function tokens(text: string): string[] {
  const state = corefileParser.startState!(4);
  const out: string[] = [];
  for (const line of text.split('\n')) {
    const stream = new StringStream(line, 4, 4);
    while (!stream.eol()) {
      stream.start = stream.pos;
      const style = corefileParser.token(stream, state);
      if (style) out.push(`${style}:${stream.current()}`);
    }
  }
  return out;
}

test('tells addresses, plugins and options apart', () => {
  expect(tokens('home.arpa:53 {\n    file db.a#b {\n        reload 30s # often\n    }\n    log . "{common}"\n}')).toEqual([
    'heading:home.arpa:53',
    'brace:{',
    'typeName:file',
    'brace:{',
    'propertyName:reload',
    'comment:# often',
    'brace:}',
    'typeName:log',
    'string:"{common}"',
    'brace:}',
  ]);
});

test('snippets and imports', () => {
  expect(tokens('(common) {\n    errors\n}\n. {\n    import common\n}').filter((s) => !s.startsWith('brace'))).toEqual([
    'heading:(common)',
    'typeName:errors',
    'heading:.',
    'keyword:import',
  ]);
});
