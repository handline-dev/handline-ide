import { tokensCss } from '@handline/tokens';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { App } from '#src/App.tsx';
import { Join } from '#src/Join.tsx';
import { GuideView, guidePage } from '#src/Guide.tsx';
import { Legal, legalPage } from '#src/Legal.tsx';
import { readInvite } from '#src/invite.ts';
import '#src/styles.css';

// The design system's variables (colours, space, radius) go in before the page's own styles use them.
const tokens = document.createElement('style');
tokens.textContent = tokensCss();
document.head.prepend(tokens);

const invite = readInvite(window.location);
const legal = legalPage(window.location.pathname);
const guide = guidePage(window.location.pathname);
const root = document.getElementById('root');
if (root) {
  createRoot(root).render(
    <StrictMode>
      {invite ? <Join invite={invite} /> : legal ? <Legal page={legal} /> : guide ? <GuideView page={guide} /> : <App />}
    </StrictMode>,
  );
}
