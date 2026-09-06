import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router } from '@angular/router';
import { SneatApiService } from '@sneat/api';
import { SneatAuthStateService } from '@sneat/auth-core';
import { APP_INFO } from '@sneat/core';
import { of } from 'rxjs';

import { JoinSpacePageComponent } from './join-space-page.component';

// The invitee's very first screen. Its failure mode is not a crash but a
// SILENT one: with nothing to render it shows "Loading your invite…" and never
// stops, so these specs pin what happens when the invite cannot be loaded.
describe('JoinSpacePageComponent', () => {
  const setup = (postAsAnonymous: () => unknown, fragment = 'pin=1234') => {
    const authState = {
      authStatus: of('notAuthenticated'),
      authUser: of(null),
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
          useValue: { postAsAnonymous, post: vi.fn() },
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
    return { component: fixture.componentInstance as any, authState };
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
    expect(c.$loadError()).toContain('could not find this invite');
  });

  it('reports a failed lookup', () => {
    const { component: c } = setup(() => ({
      subscribe: (o: { error: (e: unknown) => void }) =>
        o.error(new Error('x')),
    }));
    expect(c.$loadError()).toContain('could not find this invite');
  });

  it('refuses a link with no pin instead of calling the API', () => {
    const postAsAnonymous = vi.fn();
    const { component: c } = setup(postAsAnonymous, '');
    expect(postAsAnonymous).not.toHaveBeenCalled();
    expect(c.$loadError()).toContain('incomplete');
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
});
