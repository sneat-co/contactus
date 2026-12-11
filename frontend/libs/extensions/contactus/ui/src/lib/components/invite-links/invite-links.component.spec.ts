import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CONTACTUS_NAV_SERVICE } from '@sneat/extension-contactus-contract';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ErrorLogger } from '@sneat/core';
import { NavController } from '@ionic/angular';
import { SpaceNavService } from '@sneat/space-services';
import { SneatUserService } from '@sneat/auth-core';
import { BehaviorSubject, of } from 'rxjs';

import { InviteLinksComponent, stringHash } from './invite-links.component';

describe('InviteLinksComponent', () => {
  let component: InviteLinksComponent;
  let fixture: ComponentFixture<InviteLinksComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [InviteLinksComponent],
      providers: [
        {
          provide: ErrorLogger,
          useValue: {
            logError: vi.fn(),
            logErrorHandler: vi.fn(() => vi.fn()),
          },
        },
        { provide: NavController, useValue: {} },
        { provide: SpaceNavService, useValue: {} },
        {
          provide: SneatUserService,
          useValue: { userChanged: of(undefined), userState: of({}) },
        },
        {
          provide: CONTACTUS_NAV_SERVICE,
          useValue: {
            navigateToAddMember: vi.fn(() => Promise.resolve(true)),
          },
        },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(InviteLinksComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(InviteLinksComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  const stop = () =>
    ({ stopPropagation: vi.fn(), preventDefault: vi.fn() }) as unknown as Event;
  const navSvc = () =>
    TestBed.inject(CONTACTUS_NAV_SERVICE) as unknown as {
      navigateToAddMember: ReturnType<typeof vi.fn>;
    };

  describe('stringHash', () => {
    it('returns 0 for an empty string', () => {
      expect(stringHash('')).toBe(0);
    });
    it('is deterministic and non-zero for content', () => {
      expect(stringHash('abc')).toBe(stringHash('abc'));
      expect(stringHash('abc')).not.toBe(0);
    });
  });

  describe('goNewMember', () => {
    it('logs an error without a space id', () => {
      fixture.componentRef.setInput('contactusSpace', undefined);
      component.goNewMember(stop());
      expect(navSvc().navigateToAddMember).not.toHaveBeenCalled();
    });

    it('navigates to add member with a space id', () => {
      fixture.componentRef.setInput('contactusSpace', { id: 's1' });
      component.goNewMember(stop());
      expect(navSvc().navigateToAddMember).toHaveBeenCalledWith({ id: 's1' });
    });
  });

  describe('$inviteUrlsFor', () => {
    it('has no links while the user is unknown', () => {
      fixture.componentRef.setInput('contactusSpace', { id: 's1' });
      expect(component.$inviteUrlsFor()).toBeUndefined();
    });
  });
});

describe('InviteLinksComponent with a signed-in user', () => {
  const userChanged = new BehaviorSubject<string | undefined>('u1');

  function create(): ComponentFixture<InviteLinksComponent> {
    TestBed.configureTestingModule({
      imports: [InviteLinksComponent],
      providers: [
        { provide: ErrorLogger, useValue: { logError: vi.fn() } },
        { provide: NavController, useValue: {} },
        { provide: SpaceNavService, useValue: {} },
        {
          provide: SneatUserService,
          useValue: { userChanged, currentUserID: 'u1' },
        },
        { provide: CONTACTUS_NAV_SERVICE, useValue: {} },
      ],
    }).overrideComponent(InviteLinksComponent, {
      set: { imports: [], template: '' },
    });
    return TestBed.createComponent(InviteLinksComponent);
  }

  it('has no links without a space ID (never id=undefined)', () => {
    const fixture = create();
    expect(fixture.componentInstance.$inviteUrlsFor()).toBeUndefined();
  });

  it('has no links without the space type', () => {
    const fixture = create();
    fixture.componentRef.setInput('contactusSpace', { id: 'acme' });
    expect(fixture.componentInstance.$inviteUrlsFor()).toBeUndefined();
  });

  it('builds contributor and spectator links to the join page', () => {
    const fixture = create();
    fixture.componentRef.setInput('contactusSpace', { id: 'acme' });
    fixture.componentRef.setInput('spaceType', 'company');
    const urls = fixture.componentInstance.$inviteUrlsFor();
    expect(urls?.contributors).toMatch(/\/join\/company\?id=acme#pin=\d+$/);
    expect(urls?.spectators).toMatch(/\/join\/company\?id=acme#pin=\d+$/);
    expect(urls?.contributors).not.toBe(urls?.spectators);
  });

  it('updates the links when the signed-in user changes', () => {
    const fixture = create();
    fixture.componentRef.setInput('contactusSpace', { id: 'acme' });
    fixture.componentRef.setInput('spaceType', 'company');
    const before = fixture.componentInstance.$inviteUrlsFor()?.contributors;
    userChanged.next('u2');
    expect(fixture.componentInstance.$inviteUrlsFor()?.contributors).not.toBe(
      before,
    );
  });
});
