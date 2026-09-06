import { InjectionToken, Provider } from '@angular/core';

export interface ContactusMemberListActions {
  readonly legacyInvite: boolean;
  readonly schedule: boolean;
}

const defaultContactusMemberListActions: ContactusMemberListActions = {
  legacyInvite: true,
  schedule: true,
};

export const CONTACTUS_MEMBER_LIST_ACTIONS =
  new InjectionToken<ContactusMemberListActions>(
    'CONTACTUS_MEMBER_LIST_ACTIONS',
    {
      providedIn: 'root',
      factory: () => defaultContactusMemberListActions,
    },
  );

/** Configures host-specific actions rendered beside each Space member. */
export function provideContactusMemberListActions(
  actions: ContactusMemberListActions,
): Provider {
  return { provide: CONTACTUS_MEMBER_LIST_ACTIONS, useValue: actions };
}
