import { Title } from '@solidjs/meta';
import { Loading } from 'solid-js';
import { env } from 'virtual:solid-env/client';

import { AuthProvider } from './lib/auth';
import { Router } from './router';
import './App.css';

export default function App() {
  return (
    <AuthProvider>
      <Router>
        {(props) => (
          <>
            <Title>{env.VITE_APP_NAME}</Title>
            <Loading
              fallback={
                <main class="p-6 text-sm text-muted-foreground">
                  Loading...
                </main>
              }
            >
              {props.children}
            </Loading>
          </>
        )}
      </Router>
    </AuthProvider>
  );
}
