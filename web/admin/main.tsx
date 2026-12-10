import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { AppContext } from '../shared/ui/context';
import { bootstrapRuntime } from '../shared/api/bootstrap';
import '../shared/ui/app.css';
import { AdminApp } from './App';

const runtime = bootstrapRuntime(globalThis.location.search, globalThis.location.origin);
const container = document.getElementById('root');
if (!container) throw new Error('缺少 #root 容器');

createRoot(container).render(
  <StrictMode>
    <AppContext.Provider value={runtime}>
      <AdminApp />
    </AppContext.Provider>
  </StrictMode>,
);
