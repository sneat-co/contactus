import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { NoopAnimationsModule } from '@angular/platform-browser/animations';
import { RouterTestingModule } from '@angular/router/testing';
import { SneatUserService } from '@sneat/auth-core';
import { ErrorLogger } from '@sneat/core';
import {
  CONTACT_SERVICE,
  CONTACTUS_NAV_SERVICE,
} from '@sneat/extension-contactus-contract';
import {
  IonRouterOutlet,
  ModalController,
  NavController,
} from '@ionic/angular';
import { SpaceNavService } from '@sneat/space-services';
import { of } from 'rxjs';
import { provideContactusMemberListActions } from './contactus-member-list-actions';
import { MembersListComponent } from './members-list.component';

describe('MembersListComponent host actions', () => {
  it('renders without a calendar provider when the host disables legacy actions', async () => {
    await TestBed.configureTestingModule({
      imports: [
        MembersListComponent,
        RouterTestingModule,
        NoopAnimationsModule,
      ],
      providers: [
        provideContactusMemberListActions({
          legacyInvite: false,
          schedule: false,
        }),
        { provide: SpaceNavService, useValue: { navigateToSpaces: vi.fn() } },
        { provide: NavController, useValue: {} },
        {
          provide: SneatUserService,
          useValue: { userState: of({}), currentUserID: 'u1' },
        },
        {
          provide: CONTACT_SERVICE,
          useValue: { removeSpaceMember: vi.fn(() => of({ id: 'space1' })) },
        },
        {
          provide: CONTACTUS_NAV_SERVICE,
          useValue: { navigateToMember: vi.fn() },
        },
        { provide: ModalController, useValue: {} },
        { provide: IonRouterOutlet, useValue: {} },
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

    const fixture = TestBed.createComponent(MembersListComponent);
    fixture.componentRef.setInput('$space', { id: 'space1', type: 'group' });
    fixture.componentRef.setInput('$members', [
      {
        id: 'member1',
        brief: { type: 'person', roles: ['member'], invitesCount: 1 },
      },
    ]);
    fixture.detectChanges();
    await fixture.whenStable();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('ion-button[title="Calendar"]')).toBeNull();
    expect(host.querySelector('ion-button[title="Invite"]')).toBeNull();
    expect(host.textContent).not.toContain('Resend invite');
  });
});
