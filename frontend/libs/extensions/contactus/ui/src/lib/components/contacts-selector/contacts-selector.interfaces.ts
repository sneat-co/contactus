import {
  ContactRole,
  ContactType,
  IContactContext,
  IContactWithBriefAndSpace,
} from '@sneat/extension-contactus-contract';
import { ISpaceContext } from '@sneat/space-models';
import { ISelectorOptions } from '@sneat/ui';

export interface IContactSelectorProps {
  readonly space: ISpaceContext;
  readonly contactRole?: ContactRole;
  /** Existing component input name; retained while callers migrate from contactRoleID. */
  readonly contactRoleID?: ContactRole;
  readonly contactType?: ContactType;
  readonly parentType?: ContactType;
  readonly parentRole?: ContactRole;
  readonly parentContact?: IContactContext;
  readonly subType?: ContactRole;
  readonly subRoleRequired?: boolean;
  readonly excludeContacts?: readonly IContactContext[];
  readonly excludeContactIDs?: readonly string[];
  /** Hide contact creation when the caller must select an existing record. */
  readonly allowCreate?: boolean;
  readonly okButtonLabel?: string;
}

export interface IContactSelectorOptions extends ISelectorOptions<IContactWithBriefAndSpace> {
  readonly componentProps?: IContactSelectorProps;
}

export interface ISelectedContact {
  readonly contact: IContactContext;
  readonly role: string;
}
