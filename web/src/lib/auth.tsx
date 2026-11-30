import {
  createContext,
  createSignal,
  onSettled,
  useContext,
  type Accessor,
  type ParentProps,
} from 'solid-js';

import {
  getProviders,
  getSession,
  signIn as apiSignIn,
  signOut as apiSignOut,
  signUp as apiSignUp,
  type Providers,
  type SignInInput,
  type SignUpInput,
  type User,
} from './api';

export type AuthContextValue = {
  /** undefined while the first session read is in flight, null when signed out. */
  user: Accessor<User | null | undefined>;
  providers: Accessor<Providers>;
  pending: Accessor<boolean>;
  signIn: (input: SignInInput) => Promise<User>;
  signUp: (input: SignUpInput) => Promise<User>;
  signOut: () => Promise<void>;
  refresh: () => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | undefined>(undefined);

type AuthState = {
  user: User | null;
  providers: Providers | undefined;
};

async function fetchAuthState(): Promise<AuthState> {
  const [session, available] = await Promise.allSettled([
    getSession(),
    getProviders(),
  ]);

  return {
    user: session.status === 'fulfilled' ? session.value : null,
    providers: available.status === 'fulfilled' ? available.value : undefined,
  };
}

export function AuthProvider(props: ParentProps) {
  const [user, setUser] = createSignal<User | null | undefined>(undefined);
  const [providers, setProviders] = createSignal<Providers>({
    google: false,
    apple: false,
  });
  const [pending, setPending] = createSignal(false);

  async function refresh() {
    const state = await fetchAuthState();
    setUser(state.user);
    if (state.providers !== undefined) {
      setProviders(state.providers);
    }
  }

  onSettled(() => {
    let active = true;

    void fetchAuthState().then((state) => {
      if (!active) {
        return;
      }

      setUser(state.user);
      if (state.providers !== undefined) {
        setProviders(state.providers);
      }
    });

    return () => {
      active = false;
    };
  });

  async function signIn(input: SignInInput) {
    setPending(true);
    try {
      const next = await apiSignIn(input);
      setUser(next);

      return next;
    } finally {
      setPending(false);
    }
  }

  async function signUp(input: SignUpInput) {
    setPending(true);
    try {
      const next = await apiSignUp(input);
      setUser(next);

      return next;
    } finally {
      setPending(false);
    }
  }

  async function signOut() {
    setPending(true);
    try {
      await apiSignOut();
      setUser(null);
    } finally {
      setPending(false);
    }
  }

  const value: AuthContextValue = {
    user,
    providers,
    pending,
    signIn,
    signUp,
    signOut,
    refresh,
  };

  return <AuthContext value={value}>{props.children}</AuthContext>;
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);

  if (context === undefined) {
    throw new Error('useAuth must be used inside an AuthProvider');
  }

  return context;
}
