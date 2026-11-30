import { Title } from '@solidjs/meta';

import { AuthForm } from '~/components/auth/auth-form';

export default function Login() {
  return (
    <>
      <Title>Sign in · Studdy Buddy</Title>
      <AuthForm mode="login" />
    </>
  );
}
