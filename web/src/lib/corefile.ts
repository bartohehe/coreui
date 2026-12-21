import type { CorefileProblem } from '../api/types';

/** Explains a problem to the user. */
export function corefileProblemText({ code, line, detail }: CorefileProblem): string {
  switch (code) {
    case 'unknown':
      return `Nieznany plugin „${detail}” w linii ${line}. CoreDNS nie wystartuje z takim Corefile.`;
    case 'unclosed':
      return `Blok otwarty w linii ${line} nie ma nawiasu zamykającego.`;
    case 'extra_brace':
      return `Nadmiarowy nawias zamykający w linii ${line}. Sprawdź też, czy przed każdym { jest spacja.`;
    case 'import':
      return `Linia ${line} importuje plik ${detail}. Panel obsługuje tylko import snippetów z tego samego Corefile.`;
    case 'duplicate':
      return `Adres ${detail} w linii ${line} jest już obsługiwany przez wcześniejszy blok.`;
    case 'empty':
      return 'Corefile musi mieć co najmniej jeden blok serwera.';
    case 'syntax':
      return `Błąd składni${line > 0 ? ` w linii ${line}` : ''}. Parser CoreDNS zgłasza: ${detail}`;
  }
}

/** What the plugins do that never decide about the answer. */
export const PLUGIN_NOTES: Record<string, string> = {
  root: 'katalog plików stref',
  proxyproto: 'adres klienta zza proxy',
  quic: 'ustawienia DNS over QUIC',
  grpc_server: 'ustawienia serwera gRPC',
  https: 'ustawienia DNS over HTTPS',
  https3: 'ustawienia DNS over HTTP/3',
  timeouts: 'limity czasu',
  multisocket: 'kilka gniazd na port',
  reload: 'sprawdza zmiany w Corefile',
  bufsize: 'rozmiar bufora EDNS0',
  bind: 'adres nasłuchu',
  debug: 'tryb debugowania',
  ready: 'endpoint gotowości',
  health: 'endpoint zdrowia',
  pprof: 'profilowanie',
  shed: 'ochrona przed przeciążeniem',
  prometheus: 'eksport metryk',
  tls: 'certyfikat serwera',
  loop: 'test pętli przy starcie',
  on: 'polecenie przy starcie lub stopie',
  sign: 'podpisywanie stref DNSSEC',
};

/** What a server block answers for, in words. */
export function zonesText(zones: string[]): string {
  if (zones.includes('.')) return zones.length === 1 ? 'pozostałe nazwy' : 'wszystkie pozostałe nazwy';
  return `${zones.length === 1 ? 'strefa' : 'strefy'} ${zones.join(', ')}`;
}

/** The version from an image such as "coredns/coredns:1.15.0", if it has one. */
export function imageVersion(image: string): string | null {
  return /:v?(\d+\.\d+\.\d+)/.exec(image)?.[1] ?? null;
}
