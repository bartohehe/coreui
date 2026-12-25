import type { Analysis, Comparison, DNSResponse, Prediction, StepState, TraceStep, Zone } from '../api/types';
import type { TraceQuery } from './route';

// Sentences for the trace view. The backend sends codes; the Polish text
// lives here, where it can be tested without a browser.

export interface RailStep {
  plugin: string;
  args: string;
  state: StepState;
  label: string;
  note: string;
}

type Text = [label: string, note: string];

/** What a step says, by its reason code. v is the step's value, t the query type. */
function reasonText(reason: string, v: string, t: string): Text {
  switch (reason) {
    case 'metadata':
      return ['przechodzi dalej', 'Zbiera metadane dla logu i innych pluginów.'];
    case 'errors':
      return ['przechodzi dalej', 'Błędy z dalszych pluginów trafią do logu.'];
    case 'log':
      return ['zapisuje do logu', 'Zapytanie i kod odpowiedzi trafią do logu.'];
    case 'minimal':
      return ['przechodzi dalej', 'Z odpowiedzi z danymi usunie sekcje autorytetu i dodatkową.'];
    case 'loadbalance':
      return ['przechodzi dalej', 'Ułoży rekordy odpowiedzi w losowej kolejności.'];
    case 'cache':
      return ['sprawdza cache', `Jeśli ma tę odpowiedź, zwraca ją od razu. Nowe odpowiedzi trzyma najwyżej ${v} s.`];
    case 'cache_other_zone':
      return ['przechodzi dalej', 'Nazwa leży poza strefami tego cache.'];
    case 'hosts_answer':
      return ['odpowiada', v ? `Wpis z pliku ${v}.` : 'Wpis z pliku hosts.'];
    case 'hosts_nodata':
      return ['odpowiada: brak rekordu tego typu', `Plik hosts zna tę nazwę, ale nie ma dla niej rekordu ${t}.`];
    case 'hosts_fallthrough':
      return ['brak wpisu, fallthrough', 'Nazwy nie ma w pliku hosts, więc zapytanie idzie dalej.'];
    case 'hosts_unsupported':
      return ['przechodzi dalej', `Plik hosts nie ma rekordów ${t}, a fallthrough_unsupported przepuszcza zapytanie.`];
    case 'hosts_servfail':
      return [
        'brak wpisu, SERVFAIL',
        'Nazwy nie ma w pliku hosts, a plugin nie ma fallthrough. Bez rekordu SOA nie może odpowiedzieć NXDOMAIN, więc zwraca SERVFAIL.',
      ];
    case 'hosts_unknown_file':
      return ['nie wiadomo', `Pliku ${v} nie ma w ConfigMap, więc panel nie zna jego wpisów. Dalej zakłada, że nazwy tam nie ma.`];
    case 'file_answer':
      return ['odpowiada autorytatywnie', `Rekord ze strefy ${v}.`];
    case 'file_cname':
      return ['odpowiada aliasem', `Nazwa wskazuje na ${v}. Cel leży w tej samej strefie, więc jego rekordy są w odpowiedzi.`];
    case 'file_cname_external':
      return ['odpowiada aliasem', `Nazwa wskazuje na ${v}, którego nie ma w tej strefie. CoreDNS pyta o cel sam siebie.`];
    case 'file_wildcard':
      return ['odpowiada z wildcardu', `Nazwy nie ma w strefie, ale pasuje do rekordu ${v}.`];
    case 'file_nodata':
      return ['odpowiada: brak rekordu tego typu', `Nazwa istnieje w strefie, ale nie ma rekordu ${t}.`];
    case 'file_nxdomain':
      return ['odpowiada: brak nazwy', `Nazwy nie ma w strefie ${v}.`];
    case 'file_referral':
      return ['odsyła dalej', 'Ta część strefy należy do innych serwerów (rekord NS).'];
    case 'file_fallthrough':
      return ['brak nazwy, fallthrough', `Nazwy nie ma w strefie ${v}, więc zapytanie idzie dalej.`];
    case 'file_missing':
      return ['brak pliku strefy', `W ConfigMap nie ma pliku ${v}, więc CoreDNS nie ma tej strefy i odpowie SERVFAIL.`];
    case 'file_broken':
      return ['błąd w pliku strefy', `CoreDNS nie wczyta pliku ${v}, bo jest w nim błąd.`];
    case 'file_servfail':
      return ['SERVFAIL', 'Alias wskazuje sam na siebie, więc CoreDNS przerywa.'];
    case 'file_refused':
      return ['REFUSED', 'Nazwa leży poza strefami pluginu, a za nim nie ma już innego.'];
    case 'forward':
      return ['przekazuje do upstreamu', `Zapytanie idzie do ${v || 'upstreamu'}. Odpowiedź nie jest autorytatywna.`];
    case 'forward_outside':
      return ['przechodzi dalej', `Nazwa spoza zakresu ${v}.`];
    case 'forward_except':
      return ['przechodzi dalej', `Nazwa jest na liście except (${v}).`];
    case 'file_outside':
    case 'hosts_outside':
    case 'zone_outside':
      return ['przechodzi dalej', 'Nazwa leży poza strefami tego pluginu.'];
    case 'template_other':
      return ['przechodzi dalej', 'Szablon dotyczy innego typu zapytań.'];
    case 'not_modeled':
      return ['nie wiadomo', 'Panel nie przewiduje działania tego pluginu, więc dalsza część jest niepewna.'];
    case 'unknown_plugin':
      return ['nieznany plugin', 'Takiego pluginu nie ma w standardowej kompilacji. CoreDNS z tym Corefile nie wystartuje.'];
    case 'skipped':
      return ['nie wykonano', 'Odpowiedź wróciła wcześniej w łańcuchu.'];
    default:
      return ['przechodzi dalej', ''];
  }
}

/**
 * The steps as the rail shows them. When the real response came from the
 * cache, the rail follows it: cache answers and the rest is not run.
 */
export function railSteps(analysis: Analysis, comparison: Comparison | null): RailStep[] {
  const hit = comparison?.cache === 'hit';
  let answered = false;
  return analysis.steps.map((s: TraceStep) => {
    if (hit && answered) {
      const [label, note] = reasonText('skipped', '', analysis.type);
      return { plugin: s.plugin, args: s.args, state: 'skip', label, note };
    }
    if (hit && s.plugin === 'cache' && s.reason === 'cache') {
      answered = true;
      const left = Math.max(0, analysis.prediction.freshTtl - (comparison?.age ?? 0));
      return {
        plugin: s.plugin,
        args: s.args,
        state: 'answer',
        label: 'odpowiada z cache',
        note: `Wpis wygaśnie za ${left} s. Do tego czasu zmiany w strefie nie będą widoczne.`,
      };
    }
    const [label, note] = reasonText(s.reason, s.value ?? '', analysis.type);
    return { plugin: s.plugin, args: s.args, state: s.state, label, note };
  });
}

export function blockNote(analysis: Analysis): string {
  if (!analysis.block) return '';
  return analysis.block.zone === '.'
    ? 'Żadna węższa strefa nie pasuje, więc obsługuje blok główny.'
    : `Najdłuższa strefa pasująca do ${analysis.name}.`;
}

export function rcodeText(rcode: string, empty: boolean): string {
  switch (rcode) {
    case 'NOERROR':
      return empty ? 'Nazwa istnieje, brak danych' : 'Zapytanie obsłużone';
    case 'NXDOMAIN':
      return 'Nazwa nie istnieje';
    case 'SERVFAIL':
      return 'Serwer nie potrafił odpowiedzieć';
    case 'REFUSED':
      return 'Serwer odmówił odpowiedzi';
    case '':
      return 'Odpowiedź zależy od upstreamu';
    default:
      return `Kod odpowiedzi ${rcode}`;
  }
}

/** One sentence that explains the outcome, as under the answer in the mockup. */
export function hint(analysis: Analysis, comparison: Comparison | null): string {
  const p = analysis.prediction;
  if (comparison?.cache === 'hit') {
    return 'Odpowiedź z cache. Zmiany zapisane po jej zapamiętaniu będą widoczne dopiero po wygaśnięciu wpisu.';
  }
  switch (p.kind) {
    case 'refused':
      return 'Żaden blok w Corefile nie obsługuje tej nazwy. Dodaj blok dla jej strefy albo blok główny .:53.';
    case 'forward':
      return 'Ta nazwa nie należy do żadnej lokalnej strefy, więc trafia do upstreamu.';
    case 'nxdomain':
      return `Nazwy ${analysis.name} nie ma w strefie ${p.zone ?? analysis.block?.zone ?? ''}.`;
    case 'nodata':
      return `Nazwa istnieje, ale nie ma rekordu ${analysis.type}.`;
    case 'referral':
      return 'Klient dostaje adresy serwerów tej części strefy i pyta je sam.';
    case 'cname':
      return p.partial
        ? `Nazwa jest aliasem ${p.target}. Resztę odpowiedzi daje serwer, do którego trafia cel.`
        : `Nazwa jest aliasem ${p.target}.`;
    case 'servfail':
      return p.by
        ? 'CoreDNS nie potrafi odpowiedzieć na to zapytanie. Opis przy pluginie mówi dlaczego.'
        : 'Żaden plugin w tym bloku nie odpowiedział. Dodaj do bloku file, hosts albo forward.';
    case 'answer':
      if (p.by === 'hosts' && analysis.steps.some((s) => s.plugin === 'file')) {
        return 'Plik hosts ma pierwszeństwo przed plikiem strefy, bo hosts wykonuje się wcześniej.';
      }
      return p.by === 'file' ? 'CoreDNS odpowiedział z pliku strefy.' : `Odpowiada plugin ${p.by}.`;
    default:
      return '';
  }
}

/** Differences between prediction and reality, one sentence each. */
export function differences(p: Prediction, c: Comparison): string[] {
  const out: string[] = [];
  if (c.cache === 'hit') out.push(`Przewidywanie: ${p.by || 'brak odpowiedzi'}, odpowiedź: z cache (zapamiętana ${c.age} s temu).`);
  if (c.rcode) out.push(`Przewidywanie: ${c.rcode.predicted}, odpowiedź: ${c.rcode.actual}.`);
  if (c.authoritative) {
    out.push(
      c.authoritative.actual === 'yes'
        ? 'Odpowiedź jest autorytatywna, choć przewidywanie mówiło inaczej.'
        : 'Odpowiedź nie jest autorytatywna, choć przewidywanie mówiło inaczej.',
    );
  }
  for (const r of c.missing) out.push(`Brak przewidywanego rekordu: ${r}`);
  for (const r of c.extra) out.push(`Rekord spoza przewidywania: ${r}`);
  return out;
}

const pad = (s: string, n: number) => (s.length >= n ? `${s} ` : s.padEnd(n));

function sections(lines: string[], answer: string[], authority: string[], additional: string[]) {
  for (const [title, rrs] of [
    ['ANSWER', answer],
    ['AUTHORITY', authority],
    ['ADDITIONAL', additional],
  ] as const) {
    if (rrs.length) lines.push('', `;; ${title} SECTION:`, ...rrs);
  }
}

/** The real response in the layout of dig. */
export function digText(name: string, type: string, r: DNSResponse): string {
  const lines = [
    `;; status: ${r.rcode}, flags: ${r.flags.join(' ')}`,
    `;; ANSWER: ${r.answer.length}, AUTHORITY: ${r.authority.length}, ADDITIONAL: ${r.additional.length}`,
    '',
    ';; QUESTION SECTION:',
    `${pad(`;${name}.`, 32)}IN  ${type}`,
  ];
  sections(lines, r.answer, r.authority, r.additional);
  lines.push('', `;; Query time: ${formatMs(r.milliseconds)}`, `;; SERVER: ${r.server} (${r.tcp ? 'TCP' : 'UDP'})`);
  return lines.join('\n');
}

/** The predicted response, for when CoreDNS could not be asked. */
export function predictedText(name: string, type: string, p: Prediction): string {
  const flags = ['qr', ...(p.authoritative ? ['aa'] : []), 'rd'];
  const lines = [
    `;; status: ${p.rcode || '?'}, flags: ${flags.join(' ')}`,
    p.kind === 'forward'
      ? ';; ANSWER: ?'
      : `;; ANSWER: ${p.answer.length}${p.partial ? '+' : ''}, AUTHORITY: ${p.authority.length}, ADDITIONAL: ${p.additional.length}`,
    '',
    ';; QUESTION SECTION:',
    `${pad(`;${name}.`, 32)}IN  ${type}`,
  ];
  sections(lines, p.answer, p.authority, p.additional);
  return lines.join('\n');
}

export function formatMs(ms: number): string {
  if (ms < 0.1) return 'poniżej 0,1 ms';
  return ms < 10 ? `${ms.toFixed(1).replace('.', ',')} ms` : `${Math.round(ms)} ms`;
}

/**
 * Names to try, taken from the zones the panel shows: a few records of
 * different kinds, an address from the hosts file and a name outside every
 * zone. example.com is reserved for examples (RFC 2606).
 */
export function examples(zones: Zone[], hosts: { names: string[] }[]): TraceQuery[] {
  const out: TraceQuery[] = [];
  const add = (name: string, type: string) => {
    if (!out.some((e) => e.name === name && e.type === type)) out.push({ name, type });
  };
  for (const z of zones) {
    const fq = (n: string) => (n === '@' ? z.name : `${n}.${z.name}`);
    // The name server's own address is the least interesting record.
    const servers = new Set(z.records.filter((r) => r.type === 'NS').map((r) => r.value.replace(`.${z.name}.`, '')));
    const a = z.records.filter((r) => r.type === 'A' && r.name !== '@' && !r.name.startsWith('*') && !servers.has(r.name));
    const cname = z.records.find((r) => r.type === 'CNAME');
    const other = z.records.find((r) => r.type === 'MX' || r.type === 'SRV' || r.type === 'TXT');
    if (a[0]) add(fq(a[0].name), 'A');
    if (cname) add(fq(cname.name), 'A');
    if (other) add(fq(other.name), other.type);
    const wildcard = z.records.find((r) => r.name.startsWith('*.') || r.name === '*');
    if (wildcard) add(fq(wildcard.name.replace('*', 'test')), 'A');
  }
  const host = hosts.flatMap((h) => h.names)[0];
  if (host) add(host, 'A');
  add('example.com', 'AAAA');
  return out.slice(0, 7);
}
