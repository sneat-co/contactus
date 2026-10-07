import { ComponentFixture, TestBed } from '@angular/core/testing';
import {
  CONTACT_SERVICE,
  CONTACTUS_NAV_SERVICE,
} from '@sneat/extension-contactus-contract';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { RouterTestingModule } from '@angular/router/testing';
import { NoopAnimationsModule } from '@angular/platform-browser/animations';
import { ErrorLogger } from '@sneat/core';
import {
  NavController,
  ModalController,
  IonRouterOutlet,
} from '@ionic/angular';
import { of } from 'rxjs';
import { SpaceNavService } from '@sneat/space-services';
import { SneatUserService } from '@sneat/auth-core';
import { SCHEDULE_NAV_SERVICE } from '@sneat/extension-calendarius-contract';

import { MembersListComponent } from './members-list.component';

describe('MembersListComponent', () => {
  let component: MembersListComponent;
  let fixture: ComponentFixture<MembersListComponent>;
  let contactService: { removeSpaceMember: ReturnType<typeof vi.fn> };
  let navService: { navigateToSpaces: ReturnType<typeof vi.fn> };
  let userService: { currentUserID: string | undefined; userState: unknown };

  beforeEach(async () => {
    contactService = { removeSpaceMember: vi.fn(() => of(undefined)) };
    navService = { navigateToSpaces: vi.fn() };
    userService = { userState: of({}), currentUserID: 'u1' };
    await TestBed.configureTestingModule({
      imports: [
        MembersListComponent,
        RouterTestingModule,
        NoopAnimationsModule,
      ],
      providers: [
        { provide: SpaceNavService, useValue: navService },
        { provide: NavController, useValue: {} },
        { provide: SneatUserService, useValue: userService },
        {
          provide: CONTACT_SERVICE,
          useValue: contactService,
        },
        {
          provide: SCHEDULE_NAV_SERVICE,
          useValue: { goCalendar: vi.fn(() => Promise.resolve()) },
        },
        { provide: ModalController, useValue: {} },
        { provide: IonRouterOutlet, useValue: {} },
        {
          provide: CONTACTUS_NAV_SERVICE,
          useValue: { navigateToMember: vi.fn() },
        },
        {
          provide: ErrorLogger,
          useValue: {
            logError: vi.fn(),
            logErrorHandler: vi.fn(() => vi.fn()),
          },
        },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    }).compileComponents();

    fixture = TestBed.createComponent(MembersListComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('$space', { id: 'test-space' });
    fixture.componentRef.setInput('$members', []);
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const c = () => component as any;
  const stop = () =>
    ({ stopPropagation: vi.fn(), preventDefault: vi.fn() }) as unknown as Event;

  it('$membersToDisplay filters by role when a role is set', () => {
    fixture.componentRef.setInput('$members', [
      { id: 'a', brief: { roles: ['parent'] } },
      { id: 'b', brief: { roles: ['child'] } },
    ]);
    fixture.componentRef.setInput('$role', 'parent');
    fixture.detectChanges();
    expect(
      c()
        .$membersToDisplay()
        .map((m: { id: string }) => m.id),
    ).toEqual(['a']);
  });

  it('genderIcon maps gender to an icon', () => {
    expect(component.genderIcon({ brief: { gender: 'male' } } as never)).toBe(
      'man-outline',
    );
    expect(component.genderIcon({ brief: { gender: 'female' } } as never)).toBe(
      'woman-outline',
    );
    expect(component.genderIcon({ brief: {} } as never)).toBe('person-outline');
  });

  it('renders distinct loading, unavailable, and empty member rows', () => {
    const visibleMemberIcon = () => {
      const icon = (fixture.nativeElement as HTMLElement).querySelector(
        'ion-icon[slot="start"]',
      ) as (HTMLElement & { name: string }) | null;
      expect(icon).not.toBeNull();
      expect(icon?.name).toBe('person-outline');
      expect(icon?.classList.contains('sneat-hide-if-width-less-240')).toBe(
        false,
      );
    };

    fixture.componentRef.setInput('$members', undefined);
    fixture.detectChanges();
    visibleMemberIcon();
    const loadingRow = (fixture.nativeElement as HTMLElement).querySelector(
      'ion-item',
    );
    expect(loadingRow).not.toBeNull();
    expect(
      loadingRow?.querySelector(':scope > ion-label')?.outerHTML,
    ).toContain('Loading...');
    expect(loadingRow?.querySelector('ion-buttons')).toBeNull();
    expect(
      loadingRow?.querySelector(
        'ion-spinner[slot="end"][name="lines-small"][color="medium"]',
      ),
    ).not.toBeNull();

    fixture.componentRef.setInput('$members', null);
    fixture.detectChanges();
    visibleMemberIcon();
    const unavailableRow = (fixture.nativeElement as HTMLElement).querySelector(
      '[data-testid="members-unavailable"]',
    );
    expect(unavailableRow?.textContent).toContain('Members unavailable');
    expect(unavailableRow?.querySelector('ion-spinner')).toBeNull();

    fixture.componentRef.setInput('$members', []);
    fixture.detectChanges();
    visibleMemberIcon();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain(
      'No members',
    );
  });

  it('isInviteButtonVisible is true only for persons without a userID', () => {
    expect(c().isInviteButtonVisible({ brief: { type: 'person' } })).toBe(true);
    expect(
      c().isInviteButtonVisible({ brief: { type: 'person', userID: 'u' } }),
    ).toBe(false);
    expect(c().isInviteButtonVisible({ brief: { type: 'company' } })).toBe(
      false,
    );
  });

  it('isAgeOptionsVisible requires a family space and unknown age group', () => {
    fixture.componentRef.setInput('$space', { id: 's1', type: 'family' });
    fixture.detectChanges();
    expect(c().isAgeOptionsVisible({ brief: { type: 'person' } })).toBe(true);
    expect(
      c().isAgeOptionsVisible({ brief: { type: 'person', ageGroup: 'adult' } }),
    ).toBe(false);
  });

  it('goMember navigates to the member', () => {
    component.goMember({ id: 'm1', brief: {} } as never);
    expect(
      (
        TestBed.inject(CONTACTUS_NAV_SERVICE) as unknown as {
          navigateToMember: ReturnType<typeof vi.fn>;
        }
      ).navigateToMember,
    ).toHaveBeenCalled();
  });

  it('goSchedule navigates to the member calendar', () => {
    component.goSchedule(stop(), { id: 'm1' } as never);
    expect(
      (
        TestBed.inject(SCHEDULE_NAV_SERVICE) as unknown as {
          goCalendar: ReturnType<typeof vi.fn>;
        }
      ).goCalendar,
    ).toHaveBeenCalledWith(expect.anything(), { member: 'm1' });
  });

  it('removeMember calls the service to remove the member', () => {
    component.removeMember(stop(), { id: 'm1', brief: {} } as never);
    expect(contactService.removeSpaceMember).toHaveBeenCalledWith({
      spaceID: 'test-space',
      contactID: 'm1',
    });
  });

  it('stays on the Space page after removing another member', () => {
    const selfRemoved = vi.fn();
    component.selfRemoved.subscribe(selfRemoved);

    component.removeMember(stop(), {
      id: 'm2',
      brief: { userID: 'u2' },
    } as never);

    expect(navService.navigateToSpaces).not.toHaveBeenCalled();
    expect(selfRemoved).not.toHaveBeenCalled();
  });

  it('navigates away and emits when the current user leaves the Space', () => {
    const selfRemoved = vi.fn();
    component.selfRemoved.subscribe(selfRemoved);

    component.removeMember(stop(), {
      id: 'm1',
      brief: { userID: 'u1' },
    } as never);

    expect(selfRemoved).toHaveBeenCalledOnce();
    expect(navService.navigateToSpaces).toHaveBeenCalledWith('back');
  });

  it('navigates away when no current user can retain Space membership', () => {
    userService.currentUserID = undefined;

    component.removeMember(stop(), {
      id: 'm2',
      brief: { userID: 'u2' },
    } as never);

    expect(navService.navigateToSpaces).toHaveBeenCalledWith('back');
  });

  it('does not request removal or navigate without a Space', () => {
    Object.defineProperty(component, '$space', {
      value: () => undefined,
    });

    component.removeMember(stop(), { id: 'm1', brief: {} } as never);

    expect(contactService.removeSpaceMember).not.toHaveBeenCalled();
    expect(navService.navigateToSpaces).not.toHaveBeenCalled();
  });
});
