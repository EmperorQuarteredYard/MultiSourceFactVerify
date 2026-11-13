/**
 * Side panel entry (03 §1). Four panes: workbench / sample / config / logs.
 *
 * The sample page's iframe stays mounted while another pane is shown: the
 * workbench reads and writes it, and re-mounting would reset the form state
 * every time the user glances at the config.
 */
import { createRoot } from 'react-dom/client';
import { usePanel } from './panel';
import { ConfigPane, LogsPane, SamplePane, WorkbenchPane } from './views';
import '../../../web/shared/ui/base.css';
import type { Pane } from './panel';

const PANES: Array<{ key: Pane; label: string }> = [
  { key: 'workbench', label: '工作台' },
  { key: 'sample', label: '样例页' },
  { key: 'config', label: '配置' },
  { key: 'logs', label: '日志' },
];

function Panel() {
  const panel = usePanel();
  return (
    <div className="sp-shell">
      <div className="sp-tabs">
        {PANES.map((p) => (
          <button key={p.key} className={panel.pane === p.key ? 'on' : ''} onClick={() => panel.setPane(p.key)}>
            {p.label}
          </button>
        ))}
      </div>
      {panel.pane === 'workbench' && <WorkbenchPane panel={panel} />}
      {/* Hidden rather than unmounted so the sample iframe survives pane switches. */}
      <div style={{ display: panel.pane === 'sample' ? 'contents' : 'none' }}>
        <SamplePane panel={panel} />
      </div>
      {panel.pane === 'config' && <ConfigPane panel={panel} />}
      {panel.pane === 'logs' && <LogsPane panel={panel} />}
    </div>
  );
}

createRoot(document.getElementById('root')!).render(<Panel />);
