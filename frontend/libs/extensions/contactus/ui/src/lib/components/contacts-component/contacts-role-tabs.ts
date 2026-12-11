import { InjectionToken, Provider } from '@angular/core';
import { SpaceType } from '@sneat/core';
import { ISelectItem } from '@sneat/ui';

/**
 * The role filter tabs the contacts list shows, per space type. A space type
 * with no entry (or a single tab) shows no tabs.
 */
export type ContactsRoleTabs = Partial<
  Record<SpaceType, readonly ISelectItem[]>
>;

const allContactsTab: ISelectItem = {
  id: '',
  title: 'All',
  iconName: 'people-outline',
};

/**
 * The tabs a company space has always shown: logistics roles, used by
 * Logistus, which mounts these pages for company spaces. The default, so an
 * app that provides nothing keeps them.
 */
export const logisticsContactsRoleTabs: ContactsRoleTabs = {
  company: [
    allContactsTab,
    { id: 'freight_agent', title: 'Agents', iconName: 'body-outline' },
    { id: 'buyer', title: 'Buyers', iconName: 'cash-outline' },
    { id: 'dispatcher', title: 'Dispatchers', iconName: 'business-outline' },
    { id: 'trucker', title: 'Truckers', iconName: 'bus-outline' },
    { id: 'shipping_line', title: 'Shipping lines', iconName: 'boat-outline' },
  ],
};

/**
 * Work roles (the contract's ContactRoleWorkRelated) for company spaces; team
 * spaces show no tabs. For apps about companies and teams, e.g. Sneat Work.
 */
export const workContactsRoleTabs: ContactsRoleTabs = {
  company: [
    allContactsTab,
    { id: 'employee', title: 'Employees', iconName: 'id-card-outline' },
    { id: 'client', title: 'Clients', iconName: 'briefcase-outline' },
    { id: 'supplier', title: 'Suppliers', iconName: 'cube-outline' },
  ],
};

export const CONTACTS_ROLE_TABS = new InjectionToken<ContactsRoleTabs>(
  'CONTACTS_ROLE_TABS',
  { providedIn: 'root', factory: () => logisticsContactsRoleTabs },
);

export function provideContactsRoleTabs(tabs: ContactsRoleTabs): Provider {
  return { provide: CONTACTS_ROLE_TABS, useValue: tabs };
}
