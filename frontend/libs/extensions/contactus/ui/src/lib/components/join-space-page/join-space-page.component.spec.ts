import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router } from '@angular/router';
import { SneatApiService } from '@sneat/api';
import { SneatAuthStateService } from '@sneat/auth-core';
import { APP_INFO } from '@sneat/core';
import { BehaviorSubject, of, Subject, throwError } from 'rxjs';
import { HttpErrorResponse } from '@angular/common/http';

import { JoinSpacePageComponent } from './join-space-page.component';

// The invitee's very first screen. Its failure mode is not a crash but a
// SILENT one: with nothing to render it shows "Loading your invite…" and never
// stops, so these specs pin what happens when the invite cannot be loaded.
describe('JoinSpacePageComponent', () => {
  const post = vi.fn();
  const navigate = vi.fn();
  const navigateByUrl = vi.fn();
  beforeEach(() => {
    post.mockReset();
    navigate.mockReset();
    navigateByUrl.mockReset();
  });

  const setup = (
    postAsAnonymous: () => unknown,
    fragment = 'pin=1234',
    authUser: unknown = null,
    realTemplate = false,
    authStatus: string | BehaviorSubject<string> = 'notAuthenticated',
  ) => {
    const authState = {
      authStatus: typeof authStatus === 'string' ? of(authStatus) : authStatus,
      authUser: of(authUser),
      signInWith: vi.fn().mockResolvedValue(undefined),
      createUserWithEmailAndPassword: vi.fn().mockResolvedValue({
        userID: 'new-user',
        token: 'new-user-token',
      }),
      signInWithEmailAndPassword: vi.fn().mockResolvedValue({
        userID: 'existing-user',
        token: 'existing-user-token',
      }),
    };
    TestBed.configureTestingModule({
      imports: [JoinSpacePageComponent],
      providers: [
        { provide: APP_INFO, useValue: { appTitle: 'Test App' } },
        { provide: Router, useValue: { navigate, navigateByUrl } },
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: {
              queryParamMap: { get: () => 'invite-1' },
              fragment,
            },
          },
        },
        {
          provide: SneatApiService,
          useValue: { postAsAnonymous, post },
        },
        {
          provide: SneatAuthStateService,
          useValue: authState,
        },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    }).overrideComponent(JoinSpacePageComponent, {
      set: {
        imports: [],
        providers: [],
        ...(realTemplate ? {} : { template: '' }),
      },
    });
    const fixture = TestBed.createComponent(JoinSpacePageComponent);
    fixture.detectChanges();
    return {
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      component: fixture.componentInstance as any,
      authState,
      post,
      fixture,
    };
  };

  it('shows the invite once the API returns one', () => {
    const info = { spaceID: 's1', space: { type: 'team', title: 'A team' } };
    const { component: c } = setup(() => of(info));
    expect(c.$info()).toBe(info);
    expect(c.$loadError()).toBeUndefined();
  });

  // The API answered HTTP 200 with an EMPTY body for unknown invites
  // (sneat-core-modules#174). Treating that as success left the page spinning
  // forever, so a 200 without a spaceID must read as "not found".
  it('treats a successful but empty response as a missing invite', () => {
    const { component: c } = setup(() => of(undefined));
    expect(c.$info()).toBeUndefined();
    expect(c.$loadError()).toEqual({
      title: 'Invite not found',
      message: expect.stringContaining('could not find this invite'),
      retryable: false,
    });
  });

  it.each([404, 410])(
    'reports HTTP status %s as a missing invite without offering retry',
    (status) => {
      const { component: c } = setup(() => throwError(() => ({ status })));
      expect(c.$loadError()).toEqual({
        title: 'Invite not found',
        message: expect.stringContaining('could not find this invite'),
        retryable: false,
      });
    },
  );

  it.each([0, 500])(
    'reports HTTP status %s as temporarily unavailable and retryable',
    (status) => {
      const { component: c } = setup(() => throwError(() => ({ status })));
      expect(c.$loadError()).toEqual({
        title: 'Invite temporarily unavailable',
        message: expect.stringContaining(
          'could not load this invite right now',
        ),
        retryable: true,
      });
    },
  );

  it('retries the public lookup and shows the invite after service recovery', () => {
    const firstLookup = new Subject<unknown>();
    const info = { spaceID: 's1', space: { type: 'team', title: 'A team' } };
    const postAsAnonymous = vi
      .fn()
      .mockReturnValueOnce(firstLookup)
      .mockReturnValueOnce(of(info));
    const { component: c } = setup(postAsAnonymous);

    firstLookup.error({ status: 0 });
    expect(c.$loadError().retryable).toBe(true);

    c.loadInvite();

    expect(postAsAnonymous).toHaveBeenCalledTimes(2);
    expect(postAsAnonymous).toHaveBeenNthCalledWith(1, 'space/join_info', {
      inviteID: 'invite-1',
      pin: '1234',
    });
    expect(postAsAnonymous).toHaveBeenNthCalledWith(2, 'space/join_info', {
      inviteID: 'invite-1',
      pin: '1234',
    });
    expect(c.$info()).toBe(info);
    expect(c.$loadError()).toBeUndefined();
  });

  it('refuses a link with no pin instead of calling the API', () => {
    const postAsAnonymous = vi.fn();
    const { component: c } = setup(postAsAnonymous, '');
    expect(postAsAnonymous).not.toHaveBeenCalled();
    expect(c.$loadError()).toEqual({
      title: 'Invite link incomplete',
      message: expect.stringContaining('incomplete'),
      retryable: false,
    });
  });

  // Firebase reports providerId "firebase" for an account with several linked
  // providers; init_user_record answers 400 to any provider it does not know.
  it('does not send the Firebase providerId to init_user_record when joining', () => {
    const { component, post } = setup(
      () => of({ spaceID: 's1', space: { type: 'team', title: 'A team' } }),
      'pin=1234',
      {
        email: 'member@example.com',
        emailVerified: true,
        displayName: 'Member One',
        providerId: 'firebase',
      },
    );
    post.mockReturnValue(of({}));

    component.join();

    expect(post).toHaveBeenNthCalledWith(
      1,
      'users/init_user_record',
      {
        email: 'member@example.com',
        emailIsVerified: true,
        names: { fullName: 'Member One' },
      },
      { retryUnauthorizedOnce: true },
    );
    expect(post.mock.calls[0][1]).not.toHaveProperty('authProvider');
    expect(post).toHaveBeenNthCalledWith(
      2,
      'invites/accept_personal_invite',
      expect.objectContaining({ inviteID: 'invite-1', operation: 'accept' }),
      { retryUnauthorizedOnce: true },
    );
  });

  // sneat-go-core httpserver.HandleError: the status, and {error: {message}}.
  // The sentinels wrap facade.ErrForbidden, so a code follows "forbidden: ".
  const apiError = (status: number, message: string) =>
    new HttpErrorResponse({
      status,
      error: { error: { from: 'ReturnError', message, type: 'errorString' } },
    });
  const GATED = apiError(
    403,
    'forbidden: invite_gated: this invite can only be accepted through the product that issued it',
  );
  // POST /v0/space/join_info as sneat-core-modules writes it.
  const joinInfo = (status = 'sent') => ({
    spaceID: 's1',
    space: { type: 'team', title: 'A team' },
    invite: {
      created: '2026-10-30T10:00:00Z',
      status,
      from: { title: 'Ann' },
      to: { channel: 'email', address: 'bob@example.com', title: 'Bob' },
    },
    member: { id: 'c1', data: { names: { firstName: 'Bob' } } },
  });

  it.each([
    [
      'forbidden: invite_unavailable: this invite is no longer available',
      'This invite is no longer valid',
    ],
    [
      'forbidden: invite_attempts_exceeded: too many wrong PINs for this invite, ask for a new invite',
      'Too many attempts',
    ],
    [GATED.error.error.message, 'Open this invite in the app it was sent from'],
  ])('explains the 403 "%s" without a retry', (message, title) => {
    const { component: c } = setup(() =>
      throwError(() => apiError(403, message)),
    );
    expect(c.$loadError()).toEqual(
      expect.objectContaining({ title, retryable: false }),
    );
  });

  // A retry here would spend another of the invite's attempts.
  it.each([
    [403, 'bad value for field [pin]: invalid pin: forbidden'],
    [400, 'bad value for field [id]: invite not found by ID: invite-1'],
  ])('never offers a retry for the plain %s "%s"', (status, message) => {
    const { component: c } = setup(() =>
      throwError(() => apiError(status, message)),
    );
    expect(c.$loadError()).toEqual(
      expect.objectContaining({ title: 'Invite not found', retryable: false }),
    );
  });

  it.each(['revoked', 'declined', 'expired'])(
    'says a %s invite is no longer valid when the server still answers 200',
    (status) => {
      const { component: c } = setup(() => of(joinInfo(status)));
      expect(c.$info()).toBeUndefined();
      expect(c.$loadError().title).toBe('This invite is no longer valid');
    },
  );

  it.each(['sent', 'pending', 'sending', 'active', ''])(
    'shows an invite with the live status "%s"',
    (status) => {
      const { component: c } = setup(() => of(joinInfo(status)));
      expect(c.$info().spaceID).toBe('s1');
      expect(c.$loadError()).toBeUndefined();
    },
  );

  // join_info describes a gated invite; only accepting it is refused, and the
  // raw message used to land on the page.
  it('sends the invitee to the issuing app when accepting is refused as gated', () => {
    const { component: c, post: apiPost } = setup(() => of(joinInfo()));
    apiPost
      .mockReturnValueOnce(of({}))
      .mockReturnValueOnce(throwError(() => GATED));

    c.join();

    expect(c.$joinError()).toBeUndefined();
    expect(c.$loadError().title).toBe(
      'Open this invite in the app it was sent from',
    );
    expect(JSON.stringify(c.$loadError())).not.toContain('DataTug');
  });

  it('keeps the invite and hides the server text for a failure that may pass', () => {
    const { component: c, post: apiPost } = setup(() => of(joinInfo()));
    apiPost
      .mockReturnValueOnce(of({}))
      .mockReturnValueOnce(
        throwError(() => apiError(500, 'failed to update space record')),
      );

    c.join();

    expect(c.$loadError()).toBeUndefined();
    expect(c.$joinError()).toBe('We could not join you. Please try again.');
  });

  it('does not blame the invite for a refusal of init_user_record', () => {
    const { component: c, post: apiPost } = setup(() => of(joinInfo()));
    apiPost.mockReturnValueOnce(throwError(() => apiError(400, 'bad email')));

    c.join();

    expect(c.$loadError()).toBeUndefined();
    expect(c.$joinError()).toBe('We could not join you. Please try again.');
    expect(apiPost).toHaveBeenCalledTimes(1);
  });

  describe('a member reopening an accepted link', () => {
    it('gets a way into the space from a 200 with a spaceID', () => {
      const { component: c } = setup(() => of(joinInfo('accepted')));
      expect(c.$info()).toBeUndefined();
      expect(c.$loadError()).toEqual({
        title: 'This invite has already been accepted',
        message: 'If it was you, open the space.',
        retryable: false,
        action: {
          label: 'Open A team',
          commands: ['space', 'team', 's1'],
          requiresSignIn: true,
        },
      });
    });

    it('copes with the reduced answer for an accepted gated invite', () => {
      const { component: c } = setup(() =>
        of({
          spaceID: 's1',
          space: { type: 'team' },
          invite: { status: 'accepted', from: { title: 'Ann' }, to: null },
          member: null,
        }),
      );
      expect(c.$loadError().action.label).toBe('Open space');
    });

    it('is pointed at the app root by invite_unavailable, which has no spaceID', () => {
      const { component: c } = setup(() =>
        throwError(() =>
          apiError(
            403,
            'forbidden: invite_unavailable: this invite is no longer available',
          ),
        ),
      );
      expect(c.$loadError().message).toContain('If you already joined');
      expect(c.$loadError().message).toContain('ask for a new invite');
      expect(c.$loadError().action.commands).toEqual(['/']);
    });
  });

  // join_info echoes the inviteID in its 400 and 500 messages.
  it.each([
    [400, 'bad value for field [id]: invite not found by ID: invite_gated'],
    [
      500,
      'failed to get invite record by ID=invite_attempts_exceeded: unavailable',
    ],
    [
      400,
      'bad value for field [id]: invite not found by ID: invite_unavailable',
    ],
  ])('is not fooled by a code in the %s message "%s"', (status, message) => {
    const { component: c } = setup(() =>
      throwError(() => apiError(status, message)),
    );
    expect(c.$loadError().title).toBe(
      status === 400 ? 'Invite not found' : 'Invite temporarily unavailable',
    );
  });

  describe('when accepting is refused', () => {
    const accept = (error: unknown) => {
      const { component: c, post: apiPost } = setup(() => of(joinInfo()));
      apiPost
        .mockReturnValueOnce(of({}))
        .mockReturnValueOnce(throwError(() => error));
      c.join();
      return c;
    };

    it.each([
      'revoked invite can not be accepted: invite is revoked',
      'invite is expired: expired at: 2026-10-30',
    ])('says the invite is no longer valid for the 500 "%s"', (message) => {
      const c = accept(apiError(500, message));
      expect(c.$loadError().title).toBe('This invite is no longer valid');
      expect(c.$joinError()).toBeUndefined();
    });

    it('says too many attempts for invite_attempts_exceeded', () => {
      const c = accept(
        apiError(
          403,
          'forbidden: invite_attempts_exceeded: too many wrong PINs for this invite, ask for a new invite',
        ),
      );
      expect(c.$loadError().title).toBe('Too many attempts');
      expect(c.$joinError()).toBeUndefined();
    });

    it('offers the space to a user already represented in it', () => {
      const c = accept(
        apiError(
          403,
          'forbidden: the claiming user is already represented by another contact in this space',
        ),
      );
      expect(c.$loadError().title).toBe('You are already in this space');
      expect(c.$loadError().action.commands).toEqual(['space', 'team', 's1']);
    });

    it.each([
      [403, 'forbidden: invite was claimed by another user'],
      [400, 'bad request: pin code does not match'],
    ])('never shows the raw %s text "%s"', (status, message) => {
      const c = accept(apiError(status, message));
      expect(c.$joinError()).toBeUndefined();
      expect(c.$loadError().retryable).toBe(false);
      expect(JSON.stringify(c.$loadError())).not.toContain(message);
    });
  });

  describe('with the real template', () => {
    const button = (root: HTMLElement, label: string) =>
      Array.from(root.querySelectorAll('ion-button')).find((b) =>
        b.textContent?.includes(label),
      ) as HTMLElement | undefined;

    it.each([
      ['Google', 'signInWith', ['google.com']],
      [
        'email sign-in',
        'signInWithEmailAndPassword',
        ['member@example.com', 'secret'],
      ],
      [
        'email sign-up',
        'createUserWithEmailAndPassword',
        ['member@example.com', 'secret'],
      ],
    ] as const)(
      'requires an explicit Join after %s',
      async (mode, method, credentials) => {
        const authStatus = new BehaviorSubject('notAuthenticated');
        const postAsAnonymous = vi.fn(() => of(joinInfo()));
        const { fixture, authState } = setup(
          postAsAnonymous,
          'pin=1234',
          { email: 'member@example.com' },
          true,
          authStatus,
        );
        const root: HTMLElement = fixture.nativeElement;
        const shadow = root.querySelector('sneat-sign-in')?.shadowRoot;
        await vi.waitFor(() =>
          expect(shadow?.querySelector('form')).toBeTruthy(),
        );

        expect(root.textContent).toContain('Bob');
        expect(button(root, 'Join A team')).toBeUndefined();
        expect(shadow?.querySelectorAll('[data-provider]')).toHaveLength(1);
        authState[method].mockImplementationOnce(async () => {
          authStatus.next('authenticated');
        });

        if (mode === 'Google') {
          shadow
            ?.querySelector<HTMLButtonElement>('[data-provider="google.com"]')
            ?.click();
        } else {
          const email = shadow?.querySelector<HTMLInputElement>('[name=email]');
          const password =
            shadow?.querySelector<HTMLInputElement>('[name=password]');
          if (!email || !password) {
            throw new Error('Expected the shared email and password controls');
          }
          expect(password.autocomplete).toBe('new-password');
          if (mode === 'email sign-in') {
            const links =
              shadow.querySelectorAll<HTMLButtonElement>('[part=text-button]');
            expect(links).toHaveLength(1);
            links[0].click();
            await vi.waitFor(() =>
              expect(password.autocomplete).toBe('current-password'),
            );
          }
          email.value = credentials[0];
          password.value = credentials[1];
          shadow
            .querySelector('form')
            ?.dispatchEvent(new SubmitEvent('submit', { cancelable: true }));
        }
        expect(authState[method]).toHaveBeenCalledExactlyOnceWith(
          ...credentials,
        );
        await fixture.whenStable();
        expect(root.querySelector('sneat-sign-in')).toBeNull();
        expect(root.textContent).toContain('Signed in as member@example.com');
        expect(root.textContent).toContain('Bob');
        expect(postAsAnonymous).toHaveBeenCalledTimes(1);
        expect(post).not.toHaveBeenCalled();
        expect(navigate).not.toHaveBeenCalled();
        expect(navigateByUrl).not.toHaveBeenCalled();

        post.mockReturnValue(of({}));
        button(root, 'Join A team')?.click();
        expect(post).toHaveBeenNthCalledWith(
          2,
          'invites/accept_personal_invite',
          {
            inviteID: 'invite-1',
            pin: '1234',
            spaceID: 's1',
            operation: 'accept',
          },
          { retryUnauthorizedOnce: true },
        );
        expect(navigate).toHaveBeenCalledExactlyOnceWith([
          'space',
          'team',
          's1',
        ]);
      },
    );

    it('renders a working retry for a response arriving after render', async () => {
      const first = new Subject<unknown>();
      const second = new Subject<unknown>();
      const postAsAnonymous = vi
        .fn()
        .mockReturnValueOnce(first)
        .mockReturnValueOnce(second);
      const { fixture } = setup(postAsAnonymous, 'pin=1234', null, true);
      const root: HTMLElement = fixture.nativeElement;
      await fixture.whenStable();
      expect(root.textContent).toContain('Loading your invite');

      first.error(new HttpErrorResponse({ status: 0 }));
      await fixture.whenStable();
      expect(root.textContent).toContain('Invite temporarily unavailable');

      button(root, 'Try again')?.click();
      await fixture.whenStable();
      expect(postAsAnonymous).toHaveBeenCalledTimes(2);
      expect(root.textContent).toContain('Loading your invite');

      second.next(joinInfo());
      await fixture.whenStable();
      expect(root.textContent).toContain('A team');
      expect(button(root, 'Try again')).toBeUndefined();
    });

    it('sends a signed-out visitor through sign-in to the space', async () => {
      const lookup = new Subject<unknown>();
      const { fixture } = setup(() => lookup, 'pin=1234', null, true);
      const root: HTMLElement = fixture.nativeElement;
      await fixture.whenStable();

      lookup.next(joinInfo('accepted'));
      await fixture.whenStable();

      expect(root.textContent).toContain(
        'This invite has already been accepted',
      );
      expect(root.textContent).toContain('If it was you, open the space.');
      expect(button(root, 'Try again')).toBeUndefined();
      button(root, 'Open A team')?.click();
      expect(navigateByUrl).toHaveBeenCalledWith('/login#/space/team/s1');
      expect(navigate).not.toHaveBeenCalled();
    });

    it('opens the space directly for a signed-in member', async () => {
      const lookup = new Subject<unknown>();
      const { fixture } = setup(
        () => lookup,
        'pin=1234',
        { email: 'member@example.com' },
        true,
        'authenticated',
      );
      const root: HTMLElement = fixture.nativeElement;
      await fixture.whenStable();

      lookup.next(joinInfo('accepted'));
      await fixture.whenStable();

      button(root, 'Open A team')?.click();
      expect(navigate).toHaveBeenCalledWith(['space', 'team', 's1']);
      expect(navigateByUrl).not.toHaveBeenCalled();
    });

    it('renders the Join button and a failure to join for a signed-in invitee', async () => {
      const lookup = new Subject<unknown>();
      const { fixture, post: apiPost } = setup(
        () => lookup,
        'pin=1234',
        { email: 'member@example.com' },
        true,
        'authenticated',
      );
      const root: HTMLElement = fixture.nativeElement;
      await fixture.whenStable();

      lookup.next(joinInfo());
      await fixture.whenStable();
      expect(root.textContent).toContain('Signed in as member@example.com');
      expect(root.querySelector('sneat-sign-in')).toBeNull();

      const claim = new Subject<unknown>();
      apiPost.mockReturnValueOnce(of({})).mockReturnValueOnce(claim);
      button(root, 'Join A team')?.click();
      await fixture.whenStable();
      expect(apiPost).toHaveBeenCalledTimes(2);

      claim.error(apiError(500, 'failed to update space record'));
      await fixture.whenStable();
      expect(root.textContent).toContain(
        'We could not join you. Please try again.',
      );
      expect(root.textContent).not.toContain('failed to update space record');
      expect(button(root, 'Join A team')).toBeDefined();
    });

    it('renders the app-root action for invite_unavailable', async () => {
      const lookup = new Subject<unknown>();
      const { fixture } = setup(() => lookup, 'pin=1234', null, true);
      const root: HTMLElement = fixture.nativeElement;
      await fixture.whenStable();

      lookup.error(
        apiError(
          403,
          'forbidden: invite_unavailable: this invite is no longer available',
        ),
      );
      await fixture.whenStable();

      button(root, 'Go to my spaces')?.click();
      expect(navigate).toHaveBeenCalledWith(['/']);
    });
  });
});
