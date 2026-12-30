import { InjectionToken, type Type } from '@angular/core';

export interface IContactProfileRef {
  readonly spaceID: string;
  readonly contactID: string;
}

export interface IContactProfileNames {
  readonly firstName: string;
  readonly lastName: string;
  readonly nickname: string;
  readonly middleName?: string;
  readonly fullName?: string;
}

export interface IContactProfile extends IContactProfileNames {
  readonly id: string;
  readonly title: string;
  readonly spaceID: string;
  readonly spaceTitle: string;
  readonly revision: number;
  readonly hasRetainedName?: boolean;
  readonly fallbackTitle?: string;
}

export interface ISaveContactProfileRequest extends IContactProfileRef {
  readonly expectedRevision: number;
  readonly changes: Partial<IContactProfileNames>;
}

/**
 * The optional component renders after the contact details on the routed page.
 * Its input is named contactRef and has type IContactProfileRef.
 */
export const CONTACT_BUDGET_SECTION = new InjectionToken<Type<unknown>>(
  'Contact budget section',
);
