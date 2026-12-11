import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { NoopAnimationsModule } from '@angular/platform-browser/animations';
import { ErrorLogger } from '@sneat/core';
import { ClassName } from '@sneat/ui';
import { SpaceNavService } from '@sneat/space-services';
import { CONTACT_NAV_SERVICE } from '@sneat/extension-contactus-contract';

import { Subject } from 'rxjs';
import { ContactsComponent } from './contacts.component';
import {
  provideContactsRoleTabs,
  workContactsRoleTabs,
} from './contacts-role-tabs';

describe('ContactsComponent', () => {
  let component: ContactsComponent;
  let fixture: ComponentFixture<ContactsComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ContactsComponent, NoopAnimationsModule],
      providers: [
        { provide: ClassName, useValue: 'ContactsComponent' },
        {
          provide: ErrorLogger,
          useValue: {
            logError: vi.fn(),
            logErrorHandler: vi.fn(() => vi.fn()),
          },
        },
        {
          provide: SpaceNavService,
          useValue: {
            navigateForwardToSpacePage: vi.fn(() => Promise.resolve(true)),
          },
        },
        {
          provide: CONTACT_NAV_SERVICE,
          useValue: { goNewContactPage: vi.fn() },
        },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(ContactsComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(ContactsComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('$space', { id: 'test-space' });
    fixture.componentRef.setInput('$allContacts', []);
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const c = () => component as any;
  const stopEvent = () =>
    ({ stopPropagation: vi.fn(), preventDefault: vi.fn() }) as unknown as Event;
  const spaceNav = () =>
    TestBed.inject(SpaceNavService) as unknown as {
      navigateForwardToSpacePage: ReturnType<typeof vi.fn>;
    };
  const contactNav = () =>
    TestBed.inject(CONTACT_NAV_SERVICE) as unknown as {
      goNewContactPage: ReturnType<typeof vi.fn>;
    };

  const withContacts = (
    contacts: unknown[],
    space = { id: 's1', type: 'family' },
  ) => {
    fixture.componentRef.setInput('$space', space);
    fixture.componentRef.setInput('$allContacts', contacts);
    fixture.detectChanges();
  };

  it('$showTabs is true only for a family space without a fixed role', () => {
    withContacts([], { id: 's1', type: 'family' });
    expect(c().$showTabs()).toBe(true);
    fixture.componentRef.setInput('$roleID', 'tenant');
    fixture.detectChanges();
    expect(c().$showTabs()).toBe(false);
  });

  it('$canAdd is false for tenant/landlord roles', () => {
    fixture.componentRef.setInput('$roleID', 'tenant');
    fixture.detectChanges();
    expect(c().$canAdd()).toBe(false);
    fixture.componentRef.setInput('$roleID', 'buyer');
    fixture.detectChanges();
    expect(c().$canAdd()).toBe(true);
  });

  it('$canAdd respects callers that allow existing contacts only', () => {
    fixture.componentRef.setInput('allowAdd', false);
    fixture.detectChanges();
    expect(c().$canAdd()).toBe(false);
  });

  it('forwards checkbox selection through contactsChange', () => {
    withContacts([
      { id: 'alice', brief: { title: 'Alice' }, isChecked: false },
      { id: 'bob', brief: { title: 'Bob' }, isChecked: false },
    ]);
    const emit = vi.spyOn(component.contactsChange, 'emit');

    c().onContactCheckChanged({ id: 'bob', checked: true });

    expect(emit).toHaveBeenCalledWith([
      expect.objectContaining({ id: 'alice', isChecked: false }),
      expect.objectContaining({ id: 'bob', isChecked: true }),
    ]);
  });
  it('retains hidden contacts when checking a filtered result', () => {
    withContacts([
      { id: 'alice', brief: { title: 'Alice' }, isChecked: false },
      { id: 'bob', brief: { title: 'Bob' }, isChecked: true },
    ]);
    c().onFilterChanged('alice');
    expect(c().$contacts()).toHaveLength(1);
    const emit = vi.spyOn(component.contactsChange, 'emit');
    c().onContactCheckChanged({ id: 'alice', checked: true });
    expect(emit).toHaveBeenCalledWith([
      expect.objectContaining({ id: 'alice', isChecked: true }),
      expect.objectContaining({ id: 'bob', isChecked: true }),
    ]);
  });
  it('refuses add handlers when only existing contacts are allowed', async () => {
    fixture.componentRef.setInput('allowAdd', false);
    const emit = vi.spyOn(component.addContactClick, 'emit');
    await c().addNewContact(stopEvent());
    expect(contactNav().goNewContactPage).not.toHaveBeenCalled();
    component.goToNewContactPage = false;
    await c().addNewContact(stopEvent());
    expect(emit).not.toHaveBeenCalled();
  });

  it('contactsNumber counts contacts per role', () => {
    withContacts([
      { id: 'a', brief: { roles: ['buyer'] } },
      { id: 'b', brief: { roles: ['buyer', 'trucker'] } },
    ]);
    expect(component.contactsNumber('')).toBe(2);
    expect(component.contactsNumber('buyer')).toBe(2);
    expect(component.contactsNumber('trucker')).toBe(1);
  });

  it('onFilterChanged updates the filter signal', () => {
    c().onFilterChanged('bob');
    expect(c().$filter()).toBe('bob');
  });

  it('onRoleChanged emits the selected role', () => {
    const emit = vi.spyOn(component.roleChange, 'emit');
    c().onRoleChanged({ ...stopEvent(), detail: { value: 'buyer' } });
    expect(emit).toHaveBeenCalledWith('buyer');
  });

  it('addGroup alerts not implemented', () => {
    const alertSpy = vi.fn();
    vi.stubGlobal('alert', alertSpy);
    c().addGroup(stopEvent());
    expect(alertSpy).toHaveBeenCalled();
  });

  it('contactClicked navigates to the contact page', () => {
    component.contactClicked()(stopEvent(), { id: 'c1' } as never);
    expect(spaceNav().navigateForwardToSpacePage).toHaveBeenCalledWith(
      expect.anything(),
      'contact/c1',
      expect.anything(),
    );
  });

  it('goGroup navigates to the group page', () => {
    c().goGroup({ id: 'g1' });
    expect(spaceNav().navigateForwardToSpacePage).toHaveBeenCalledWith(
      expect.anything(),
      'group/g1',
      expect.anything(),
    );
  });

  it('addNewContact navigates to the new-contact page', async () => {
    await c().addNewContact(stopEvent());
    expect(contactNav().goNewContactPage).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'test-space' }),
      expect.objectContaining({ group: undefined, role: undefined }),
    );
  });

  it('addNewContact passes the current group and role so the wizard can skip them', async () => {
    fixture.componentRef.setInput('$roleID', 'parent');
    fixture.componentRef.setInput('$groupID', 'family');
    fixture.detectChanges();
    await c().addNewContact(stopEvent());
    expect(contactNav().goNewContactPage).toHaveBeenCalledWith(
      expect.anything(),
      { group: 'family', role: 'parent' },
    );
  });

  it('contactSelectionChanged emits the toggled contacts', () => {
    withContacts([{ id: 'a', isChecked: false }]);
    const emit = vi.spyOn(component.contactsChange, 'emit');
    c().contactSelectionChanged({ id: 'a', checked: true });
    expect(emit).toHaveBeenCalledWith([
      expect.objectContaining({ id: 'a', isChecked: true }),
    ]);
  });

  it('addNewContact emits addContactClick when not navigating to a page', async () => {
    component.goToNewContactPage = false;
    const emit = vi.spyOn(component.addContactClick, 'emit');
    await c().addNewContact(stopEvent());
    expect(emit).toHaveBeenCalled();
    expect(contactNav().goNewContactPage).not.toHaveBeenCalled();
  });

  describe('ngOnInit command handling', () => {
    it('resets selected contacts on the reset_selected command', () => {
      const command$ = new Subject<{ name: string; event?: Event }>();
      component.command = command$;
      withContacts([{ id: 'a', isChecked: true }]);
      component.ngOnInit();
      const emit = vi.spyOn(component.contactsChange, 'emit');
      command$.next({ name: 'reset_selected' });
      expect(emit).toHaveBeenCalledWith([
        expect.objectContaining({ id: 'a', isChecked: false }),
      ]);
    });
  });

  describe('role tabs (CONTACTS_ROLE_TABS)', () => {
    const tabIDs = () => (c().$roles() as { id: string }[]).map((r) => r.id);

    it('keeps the logistics tabs for a company space by default', () => {
      withContacts([], { id: 's1', type: 'company' });
      expect(tabIDs()).toEqual([
        '',
        'freight_agent',
        'buyer',
        'dispatcher',
        'trucker',
        'shipping_line',
      ]);
    });

    it('shows no tabs for family or team spaces by default', () => {
      withContacts([], { id: 's1', type: 'family' });
      expect(tabIDs()).toEqual([]);
      withContacts([], { id: 's2', type: 'team' });
      expect(tabIDs()).toEqual([]);
    });
  });
});

describe('ContactsComponent with work role tabs', () => {
  it('shows work roles for a company space and none for a team', async () => {
    await TestBed.configureTestingModule({
      imports: [ContactsComponent, NoopAnimationsModule],
      providers: [
        { provide: ClassName, useValue: 'ContactsComponent' },
        {
          provide: ErrorLogger,
          useValue: {
            logError: vi.fn(),
            logErrorHandler: vi.fn(() => vi.fn()),
          },
        },
        { provide: SpaceNavService, useValue: {} },
        { provide: CONTACT_NAV_SERVICE, useValue: {} },
        provideContactsRoleTabs(workContactsRoleTabs),
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(ContactsComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
    const fixture = TestBed.createComponent(ContactsComponent);
    const roles = () =>
      (
        fixture.componentInstance as unknown as {
          $roles(): { id: string; title: string }[];
        }
      ).$roles();
    fixture.componentRef.setInput('$allContacts', []);
    fixture.componentRef.setInput('$space', { id: 's1', type: 'company' });
    fixture.detectChanges();
    expect(roles().map((r) => r.title)).toEqual([
      'All',
      'Employees',
      'Clients',
      'Suppliers',
    ]);
    fixture.componentRef.setInput('$space', { id: 's2', type: 'team' });
    fixture.detectChanges();
    expect(roles()).toEqual([]);
  });
});
