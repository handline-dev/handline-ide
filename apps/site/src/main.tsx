import { tokensCss } from '@handline/tokens';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { App } from '#src/App.tsx';
import '#src/styles.css';

// The design system's variables (colours, space, radius) go in before the page's own styles use them.
const tokens = document.createElement('style');
tokens.textContent = tokensCss();
document.head.prepend(tokens);

const root = document.getElementById('root');
if (root) {
  createRoot(root).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
}
