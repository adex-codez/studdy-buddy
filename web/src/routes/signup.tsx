import { Title } from '@solidjs/meta';

import { AuthForm } from '~/components/auth/auth-form';

export default function SignUp() {
  return (
    <>
      <Title>Create an account · Studdy Buddy</Title>
      <AuthForm mode="signup" />
    </>
  );
}
