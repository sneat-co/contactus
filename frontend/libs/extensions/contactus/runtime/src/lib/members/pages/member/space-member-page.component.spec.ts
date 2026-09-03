import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { SpaceMemberPageComponent } from './space-member-page.component';
import { provideContactusMocks } from '../../../testing/test-utils';
import { ContactService } from '../../../services';
import { NavController } from '@ionic/angular';
import { SneatApiService } from '@sneat/api';
import { SneatUserService } from '@sneat/auth-core';
import { of, throwError } from 'rxjs';

// The real ContactService (used by the route suite at the bottom of this file)
// builds a Firestore collection reference in its constructor, which the mocked
// Firestore cannot satisfy. Same stub contact-service.spec.ts uses.
vi.mock('firebase/firestore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('firebase/firestore')>();
  return {
    ...actual,
    collection: vi.fn().mockReturnValue({}),
  };
});

interface ITestable {
  removeMember(): void;
  memberContext?: unknown;
  $spaceRef: { set(v: unknown): void };
}

describe('SpaceMemberPageComponent', () => {
  let component: SpaceMemberPageComponent;
  let testable: ITestable;
  let fixture: ComponentFixture<SpaceMemberPageComponent>;
  let contactService: { removeSpaceMember: ReturnType<typeof vi.fn> };
  let navController: { pop: ReturnType<typeof vi.fn> };

  beforeEach(async () => {
    contactService = { removeSpaceMember: vi.fn(() => of(undefined)) };
    navController = { pop: vi.fn(() => Promise.resolve(true)) };
    await TestBed.configureTestingModule({
      imports: [SpaceMemberPageComponent],
      providers: [
        provideContactusMocks(),
        { provide: ContactService, useValue: contactService },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(SpaceMemberPageComponent, {
        set: {
          imports: [],
          template: '',
          providers: [
            { provide: ContactService, useValue: contactService },
            { provide: NavController, useValue: navController },
          ],
        },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(SpaceMemberPageComponent);
    component = fixture.componentInstance;
    testable = component as unknown as ITestable;
    // Let the component's own ngOnInit (route-param tracking) settle first —
    // it resets $spaceRef from the (route-less) mocked ActivatedRoute. Only
    // then apply the test's explicit space/member context so it's the value
    // that sticks.
    fixture.detectChanges();
    await fixture.whenStable();
    testable.$spaceRef.set({ id: 'space1' });
    testable.memberContext = { id: 'm1', brief: { title: 'Bob' } };
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  describe('removeMember', () => {
    it('aborts when the confirm dialog is declined', () => {
      vi.stubGlobal(
        'confirm',
        vi.fn(() => false),
      );
      testable.removeMember();
      expect(contactService.removeSpaceMember).not.toHaveBeenCalled();
    });

    it('removes the member and pops the nav stack when confirmed', () => {
      vi.stubGlobal(
        'confirm',
        vi.fn(() => true),
      );
      testable.removeMember();
      expect(contactService.removeSpaceMember).toHaveBeenCalledWith({
        spaceID: 'space1',
        contactID: 'm1',
      });
      expect(navController.pop).toHaveBeenCalled();
    });

    it('aborts when the member has no id', () => {
      testable.memberContext = { brief: { title: 'Bob' } };
      vi.stubGlobal(
        'confirm',
        vi.fn(() => true),
      );
      testable.removeMember();
      expect(contactService.removeSpaceMember).not.toHaveBeenCalled();
    });

    it('does not pop when removal fails', () => {
      contactService.removeSpaceMember.mockReturnValue(
        throwError(() => new Error('boom')),
      );
      vi.stubGlobal(
        'confirm',
        vi.fn(() => true),
      );
      testable.removeMember();
      expect(navController.pop).not.toHaveBeenCalled();
    });
  });
});

// The suite above mocks ContactService wholesale, so it can only see that the
// component asks the service to remove a member -- never which HTTP route the
// service then posts to. That is exactly the gap issue #89 fell through: the
// component was correct, the service posted to `contactus/remove_team_member`,
// a path the backend registers nowhere, and every removal from the browser
// 404'd with a green suite.
//
// This suite wires the REAL ContactService to a spied SneatApiService so the
// whole chain -- "Leave team" click -> component -> service -> HTTP path -- is
// asserted end to end.
describe('SpaceMemberPageComponent "Leave team" posts to the registered route', () => {
  const currentUserID = 'u1';
  const ownContactID = 'own-contact';

  let testable: ITestable;
  let fixture: ComponentFixture<SpaceMemberPageComponent>;
  let apiService: { post: ReturnType<typeof vi.fn> };

  beforeEach(async () => {
    apiService = { post: vi.fn(() => of({})) };
    await TestBed.configureTestingModule({
      imports: [SpaceMemberPageComponent],
      providers: [
        provideContactusMocks(),
        // Listed AFTER the mocks so these win: the real service under a spied
        // API, and a signed-in user who IS the member being viewed -- the
        // condition under which the button reads "Leave team"
        // (space-member-page.component.html).
        ContactService,
        { provide: SneatApiService, useValue: apiService },
        {
          provide: SneatUserService,
          useValue: {
            user$: of({}),
            userState: of({}),
            userChanged: of(undefined),
            currentUserID,
          },
        },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(SpaceMemberPageComponent, {
        set: {
          imports: [],
          template: '',
          // Deliberately NOT overriding ContactService here, so the component
          // resolves the real one from the TestBed injector.
          providers: [
            {
              provide: NavController,
              useValue: { pop: vi.fn(() => Promise.resolve(true)) },
            },
          ],
        },
      })
      .compileComponents();

    fixture = TestBed.createComponent(SpaceMemberPageComponent);
    testable = fixture.componentInstance as unknown as ITestable;
    fixture.detectChanges();
    await fixture.whenStable();
    testable.$spaceRef.set({ id: 'space1' });
    testable.memberContext = {
      id: ownContactID,
      brief: { title: 'Me', userID: currentUserID },
    };
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('posts to contactus/remove_space_member with the caller’s own contact id', () => {
    vi.stubGlobal(
      'confirm',
      vi.fn(() => true),
    );

    testable.removeMember();

    expect(apiService.post).toHaveBeenCalledWith('contactus/remove_space_member', {
      spaceID: 'space1',
      contactID: ownContactID,
    });
  });

  it('posts to no other route', () => {
    vi.stubGlobal(
      'confirm',
      vi.fn(() => true),
    );

    testable.removeMember();

    expect(apiService.post).toHaveBeenCalledTimes(1);
    const postedPath = apiService.post.mock.calls[0][0];
    expect(postedPath).toBe('contactus/remove_space_member');
    // The 404 route this replaced must never come back.
    expect(postedPath).not.toBe('contactus/remove_team_member');
  });
});
