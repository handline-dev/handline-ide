import assert from 'node:assert/strict';
import { test } from 'node:test';
import { languageOf, localeOf, pickVoice, sentences, speakable, type VoiceInfo } from '#src/voice-text.ts';

test('speakable skips code blocks, pictures and links, and drops the marks around words', () => {
  const md = [
    '## Done',
    'I fixed **the build** in `go/kit`. See [the log](https://x.dev/log).',
    '',
    '```go',
    'func main() {}',
    '```',
    '- first point',
    '> quoted _words_',
    '![shot](a.png) https://example.com/page',
  ].join('\n');
  assert.equal(speakable(md), 'Done\nI fixed the build in go/kit. See the log.\nfirst point\nquoted words');
});

test('speakable drops an unclosed code block to the end', () => {
  assert.equal(speakable('Here:\n```\nrm -rf x'), 'Here:');
});

test('sentences cut at marks and lines, and keep numbers and code names whole', () => {
  assert.deepEqual(sentences('안녕하세요. 회의는 3.5시에 시작합니다!\nNext line\nSee v1.2 now? Yes.'), [
    '안녕하세요.',
    '회의는 3.5시에 시작합니다!',
    'Next line',
    'See v1.2 now?',
    'Yes.',
  ]);
  assert.deepEqual(sentences('---\n\n…'), []);
});

test('languageOf reads the script, and the device language for Latin text', () => {
  assert.equal(languageOf('빌드를 고쳤습니다 in go/kit', 'en-US'), 'ko');
  assert.equal(languageOf('Fixed the build', 'ko-KR'), 'en');
  assert.equal(languageOf('Le build est réparé', 'fr-FR'), 'fr');
  assert.equal(languageOf('ビルドを直しました', 'en-US'), 'ja');
  assert.equal(languageOf('12345', 'ko-KR'), 'ko');
});

const v = (id: string, lang: string, quality = 1): VoiceInfo => ({ id, name: id.split('.').pop()!, lang, quality });

test('pickVoice takes a plain voice of the language, the best quality, then the person region', () => {
  const voices = [
    v('com.apple.eloquence.ko-KR.Eddy', 'ko-KR'),
    v('com.apple.voice.compact.ko-KR.Yuna', 'ko-KR'),
    v('com.apple.voice.compact.en-GB.Daniel', 'en-GB'),
    v('com.apple.voice.compact.en-US.Samantha', 'en-US'),
    v('com.apple.voice.enhanced.en-AU.Karen', 'en-AU', 2),
    v('com.apple.speech.synthesis.voice.Bubbles', 'en-US'),
  ];
  assert.equal(pickVoice(voices, 'ko', 'en-KR')?.name, 'Yuna');
  assert.equal(pickVoice(voices, 'en', 'en-GB')?.name, 'Karen');
  assert.equal(pickVoice(voices.slice(0, 4), 'en', 'en-GB')?.name, 'Daniel');
  assert.equal(pickVoice(voices.slice(0, 4), 'en', 'ko-KR')?.name, 'Samantha');
  assert.equal(pickVoice(voices, 'ja', 'ko-KR'), null);
});

test('localeOf asks for the person region when it speaks that language', () => {
  assert.equal(localeOf('en', 'en-GB'), 'en-GB');
  assert.equal(localeOf('ko', 'en-KR'), 'ko-KR');
  assert.equal(localeOf('xx', 'en-US'), 'xx');
});

test('a sentence longer than 300 characters is cut at a comma or a space', () => {
  const long = `${'가나다 '.repeat(60)}, ${'라마 '.repeat(60)}`;
  const parts = sentences(long);
  assert.ok(parts.length > 1);
  assert.ok(parts.every((p) => p.length <= 300));
  assert.equal(parts.join(' ').replace(/\s+/g, ''), long.replace(/\s+/g, ''));
});
