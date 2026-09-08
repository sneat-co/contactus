import { IMediaRef } from '@sneat/extension-media-contract';

export interface IContactAvatarMediaCarrier {
  readonly avatarMedia?: IMediaRef;
}

// effectiveContactAvatarMedia preserves the scope hierarchy without copying a
// root-user avatar into a contact. The caller supplies a linked user's global
// avatar only when it has already resolved that user representation.
export function effectiveContactAvatarMedia(
  contact: IContactAvatarMediaCarrier | null | undefined,
  linkedUserAvatar: IMediaRef | undefined,
): IMediaRef | undefined {
  return contact?.avatarMedia || linkedUserAvatar;
}
