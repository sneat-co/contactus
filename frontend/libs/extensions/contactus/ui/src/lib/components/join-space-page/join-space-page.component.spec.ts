import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router } from '@angular/router';
import { SneatApiService } from '@sneat/api';
import { SneatAuthStateService } from '@sneat/auth-core';
import { APP_INFO } from '@sneat/core';
import { of, Subject, throwError } from 'rxjs';

import { JoinSpacePageComponent } from './join-space-page.component';

// The invitee's very first screen. Its failure mode is not a crash but a
// SILENT one: with nothing to render it shows "Loading your invite…" and never
// stops, so these specs pin what happens when the invite cannot be loaded.
describe('JoinSpacePageComponent', () => {
  const post = vi.fn();
  beforeEach(() => post.mockReset());

  const setup = (
    postAsAnonymous: () => unknown,
    fragment = 'pin=1234',
    authUser: unknown = null,
  ) => {
    const authState = {
      authStatus: of('notAuthenticated'),
      authUser: of(authUser),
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
        { provide: Router, useValue: { navigate: vi.fn() } },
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
      set: { imports: [], template: '', providers: [] },
    });
    const fixture = TestBed.createComponent(JoinSpacePageComponent);
    fixture.detectChanges();
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    return { component: fixture.componentInstance as any, authState, post };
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

  it('creates an account through the auth facade in sign-up mode', () => {
    const { component, authState } = setup(() =>
      of({
        spaceID: 's1',
        space: { type: 'team', title: 'A team' },
      }),
    );
    component.email = 'new@example.com';
    component.password = 'secret';

    component.continueWithEmail();

    expect(authState.createUserWithEmailAndPassword).toHaveBeenCalledWith(
      'new@example.com',
      'secret',
    );
    expect(authState.signInWithEmailAndPassword).not.toHaveBeenCalled();
  });

  it('signs in through the auth facade after switching modes', () => {
    const { component, authState } = setup(() =>
      of({
        spaceID: 's1',
        space: { type: 'team', title: 'A team' },
      }),
    );
    component.email = 'member@example.com';
    component.password = 'secret';
    component.toggleSignUp();

    component.continueWithEmail();

    expect(authState.signInWithEmailAndPassword).toHaveBeenCalledWith(
      'member@example.com',
      'secret',
    );
    expect(authState.createUserWithEmailAndPassword).not.toHaveBeenCalled();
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

    expect(post).toHaveBeenNthCalledWith(1, 'users/init_user_record', {
      email: 'member@example.com',
      emailIsVerified: true,
      names: { fullName: 'Member One' },
    });
    expect(post.mock.calls[0][1]).not.toHaveProperty('authProvider');
    expect(post).toHaveBeenNthCalledWith(
      2,
      'invites/accept_personal_invite',
      expect.objectContaining({ inviteID: 'invite-1', operation: 'accept' }),
    );
  });
});
