import { describe, expect, it } from 'vitest';
import { IMediaRef } from '@sneat/extension-media-contract';
import { effectiveContactAvatarMedia } from './contact-avatar-media';

describe('effectiveContactAvatarMedia', () => {
  const globalAvatar: IMediaRef = { mediaID: 'global-avatar' };
  const spaceAvatar: IMediaRef = { mediaID: 'space-avatar' };

  it('prefers the Contactus space override', () => {
    expect(
      effectiveContactAvatarMedia({ avatarMedia: spaceAvatar }, globalAvatar),
    ).toBe(spaceAvatar);
  });

  it('falls back to a linked user avatar without copying it', () => {
    expect(effectiveContactAvatarMedia({}, globalAvatar)).toBe(globalAvatar);
  });
});
