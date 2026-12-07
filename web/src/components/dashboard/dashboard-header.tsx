import type { User } from '~/lib/api';

import { BrandLockup } from './brand';
import { UserMenu } from './user-menu';

export function DashboardHeader(props: {
  user: User;
  onSignOut: () => Promise<void>;
}) {
  return (
    <header class="sticky top-0 z-40 border-b border-hairline/80 bg-page/80 backdrop-blur-md">
      <div class="mx-auto flex h-16 w-full max-w-7xl items-center justify-between gap-4 px-5 sm:px-8">
        <BrandLockup />
        <UserMenu onSignOut={props.onSignOut} user={props.user} />
      </div>
    </header>
  );
}
