import type { PanelConfig } from '../api/types';

/** Warns that Argo CD may undo what the panel saves. */
export function ArgoCDNotice({ config }: { config: PanelConfig }) {
  // In read-only mode there is nothing to undo.
  if (!config.argoCD || config.readOnly) return null;
  const { certainty, application } = config.argoCD;
  const name = (
    <span className="mono">
      {config.namespace}/{config.configMap}
    </span>
  );
  return (
    <p className="notice">
      {certainty === 'certain' ? (
        <>
          ConfigMap {name} należy do aplikacji Argo CD <span className="mono">{application}</span>.
        </>
      ) : (
        <>
          ConfigMap {name} ma etykietę <span className="mono">app.kubernetes.io/instance: {application}</span>, więc
          prawdopodobnie zarządza nim Argo CD.
        </>
      )}{' '}
      Następna synchronizacja cofnie zmiany zapisane w panelu, a przy włączonym self-heal stanie się to od razu. Tak się
      nie stanie, jeśli aplikacja ma <span className="mono">ignoreDifferences</span> dla danych tego ConfigMap.
    </p>
  );
}
