import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import {
  IInviteService,
  INVITE_SERVICE,
} from '@sneat/extension-contactus-contract';
import { firstValueFrom, of, Subject, throwError } from 'rxjs';
import {
  MemberInvitesService,
  memberContactTitle,
} from './member-invites.service';

describe('memberContactTitle', () => {
  it('preserves member-list structured name precedence', () => {
    expect(
      memberContactTitle({
        id: 'contact1',
        brief: {
          type: 'person',
          names: {
            fullName: 'Pat Q. Dobbs',
            firstName: 'Pat',
            lastName: 'Dobbs',
          },
        },
      }),
    ).toBe('Pat Dobbs');
  });

  it('falls back to the existing contact ID copy', () => {
    expect(
      memberContactTitle({ id: 'contact1', brief: { type: 'person' } }),
    ).toBe('contact1');
  });
});

describe('MemberInvitesService', () => {
  const api = { post: vi.fn() };
  const invites: Pick<
    IInviteService,
    'createInviteForMember' | 'getInviteLinkForMember'
  > = {
    createInviteForMember: vi.fn(),
    getInviteLinkForMember: vi.fn(),
  };

  beforeEach(() => {
    vi.clearAllMocks();
    TestBed.configureTestingModule({
      providers: [
        MemberInvitesService,
        { provide: SneatApiService, useValue: api },
        { provide: INVITE_SERVICE, useValue: invites },
      ],
    });
  });

  it('creates one contact and retries a failed invite against its returned ID', async () => {
    api.post.mockReturnValue(of({ id: 'contact1' }));
    vi.mocked(invites.createInviteForMember)
      .mockReturnValueOnce(throwError(() => new Error('delivery unavailable')))
      .mockReturnValueOnce(of({ invite: { id: 'invite1', pin: '4321' } }));
    const service = TestBed.inject(MemberInvitesService);

    await expect(
      firstValueFrom(
        service.invitePersonToSpace(
          'space1',
          'member',
          'Pat',
          'Dobbs',
          'Please join',
          'pat@example.test',
        ),
      ),
    ).rejects.toThrow('delivery unavailable');

    await expect(
      firstValueFrom(
        service.invitePersonToSpace(
          'space1',
          'member',
          'Pat',
          'Dobbs',
          'Please join',
          'pat@example.test',
        ),
      ),
    ).resolves.toEqual({
      memberID: 'contact1',
      inviteID: 'invite1',
      pin: '4321',
    });

    expect(api.post).toHaveBeenCalledTimes(1);
    expect(invites.createInviteForMember).toHaveBeenCalledTimes(2);
    expect(invites.createInviteForMember).toHaveBeenNthCalledWith(1, {
      spaceID: 'space1',
      to: {
        channel: 'email',
        address: 'pat@example.test',
        memberID: 'contact1',
      },
      message: 'Please join',
      send: true,
    });
    expect(invites.createInviteForMember).toHaveBeenNthCalledWith(2, {
      spaceID: 'space1',
      to: {
        channel: 'email',
        address: 'pat@example.test',
        memberID: 'contact1',
      },
      message: 'Please join',
      send: true,
    });
  });

  it('shares one in-flight contact creation across concurrent subscribers', async () => {
    const createdMember = new Subject<{ id: string }>();
    api.post.mockReturnValue(createdMember);
    vi.mocked(invites.createInviteForMember).mockReturnValue(
      of({ invite: { id: 'invite1', pin: '4321' } }),
    );
    const service = TestBed.inject(MemberInvitesService);

    const first = firstValueFrom(
      service.invitePersonToSpace(
        'space1',
        'member',
        'Pat',
        '',
        '',
        'pat@example.test',
      ),
    );
    const second = firstValueFrom(
      service.invitePersonToSpace(
        'space1',
        'member',
        'Pat',
        '',
        '',
        'pat@example.test',
      ),
    );
    createdMember.next({ id: 'contact1' });
    createdMember.complete();

    await expect(Promise.all([first, second])).resolves.toHaveLength(2);
    expect(api.post).toHaveBeenCalledTimes(1);
  });

  it('scopes a pending contact to the actor, Space, role, names, and email', async () => {
    api.post.mockImplementation(() =>
      of({ id: `contact${api.post.mock.calls.length}` }),
    );
    vi.mocked(invites.createInviteForMember).mockReturnValue(
      throwError(() => new Error('delivery unavailable')),
    );
    const service = TestBed.inject(MemberInvitesService);

    const attempts = [
      ['space1', 'member', 'Pat', 'Dobbs', 'pat@example.test', 'user1'],
      ['space2', 'member', 'Pat', 'Dobbs', 'pat@example.test', 'user1'],
      ['space2', 'owner', 'Pat', 'Dobbs', 'pat@example.test', 'user1'],
      ['space2', 'owner', 'Robin', 'Dobbs', 'pat@example.test', 'user1'],
      ['space2', 'owner', 'Robin', 'Jones', 'pat@example.test', 'user1'],
      ['space2', 'owner', 'Robin', 'Jones', 'robin@example.test', 'user1'],
      ['space2', 'owner', 'Robin', 'Jones', 'robin@example.test', 'user2'],
    ] as const;

    for (const [
      spaceID,
      role,
      firstName,
      lastName,
      email,
      userID,
    ] of attempts) {
      await expect(
        firstValueFrom(
          service.invitePersonToSpace(
            spaceID,
            role,
            firstName,
            lastName,
            '',
            email,
            userID,
          ),
        ),
      ).rejects.toThrow('delivery unavailable');
    }

    expect(api.post).toHaveBeenCalledTimes(attempts.length);
    expect(invites.createInviteForMember).toHaveBeenLastCalledWith(
      expect.objectContaining({
        spaceID: 'space2',
        to: expect.objectContaining({ memberID: `contact${attempts.length}` }),
      }),
    );
  });
});
