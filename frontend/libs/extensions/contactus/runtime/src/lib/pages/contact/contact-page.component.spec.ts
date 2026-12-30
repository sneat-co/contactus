import { Component, CUSTOM_ELEMENTS_SCHEMA, input } from '@angular/core';
import { By } from '@angular/platform-browser';
import { ActivatedRoute, convertToParamMap } from '@angular/router';
import { provideIonicAngular } from '@ionic/angular';
import { ContactDetailsComponent } from '@sneat/extension-contactus-ui';
import { SpaceService, SpaceServiceModule } from '@sneat/space-services';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { ContactPageComponent } from './contact-page.component';
import { provideContactusMocks } from '../../testing/test-utils';
import {
  ContactService,
  ContactusSpaceService,
  ContactusServicesModule,
} from '../../services';
import { SneatNavService } from '@sneat/core';
import { BehaviorSubject, NEVER, of, Subject, throwError } from 'rxjs';
import { CONTACT_BUDGET_SECTION, IContactProfile, IContactProfileRef } from '../../services/contact-profile';
import { ContactProfileEditorComponent } from './contact-profile-editor.component';

interface ITestable {
  saveAddress(e: unknown): void;
  deleteContact(): void;
  watchItemChanges(): { subscribe(o: unknown): void };
  onSpaceIdChanged(): void;
  $item: { set(v: unknown): void; (): { brief?: unknown } };
  $spaceRef: { set(v: unknown): void };
}

describe('CommuneContactPage', () => {
  let component: ContactPageComponent;
  let testable: ITestable;
  let fixture: ComponentFixture<ContactPageComponent>;
  let contactService: {
    updateContact: ReturnType<typeof vi.fn>;
    deleteContact: ReturnType<typeof vi.fn>;
    watchContactById: ReturnType<typeof vi.fn>;
    watchChildContacts: ReturnType<typeof vi.fn>;
  };
  let navService: { goBack: ReturnType<typeof vi.fn> };

  const setSpace = (id: string) => testable.$spaceRef.set({ id });
  const setContact = (v: unknown) => testable.$item.set(v);

  beforeEach(async () => {
    contactService = {
      updateContact: vi.fn(() => of(undefined)),
      deleteContact: vi.fn(() => of(undefined)),
      watchContactById: vi.fn(() => of({})),
      watchChildContacts: vi.fn(() => of([])),
    };
    navService = { goBack: vi.fn() };
    await TestBed.configureTestingModule({
      imports: [ContactPageComponent],
      providers: [
        provideContactusMocks(),
        { provide: ContactService, useValue: contactService },
        { provide: SneatNavService, useValue: navService },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(ContactPageComponent, {
        set: {
          imports: [],
          template: '',
          providers: [
            { provide: ContactService, useValue: contactService },
            { provide: SneatNavService, useValue: navService },
          ],
        },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(ContactPageComponent);
    component = fixture.componentInstance;
    testable = component as unknown as ITestable;
    // Let the component's own ngOnInit (route-param tracking) settle first —
    // it resets $spaceRef from the (route-less) mocked ActivatedRoute. Only
    // then apply the test's explicit space context so it's the value that
    // sticks.
    fixture.detectChanges();
    await fixture.whenStable();
    setSpace('space1');
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  describe('saveAddress', () => {
    it('reports an error when contact id is missing', () => {
      const save = {
        object: { countryID: 'GB' },
        error: vi.fn(),
        success: vi.fn(),
      };
      testable.saveAddress(save);
      expect(save.error).toHaveBeenCalled();
      expect(contactService.updateContact).not.toHaveBeenCalled();
    });

    it('calls updateContact and reports success', () => {
      setContact({ id: 'c1', space: { id: 'space1' } });
      const save = {
        object: { countryID: 'GB' },
        error: vi.fn(),
        success: vi.fn(),
      };
      testable.saveAddress(save);
      expect(contactService.updateContact).toHaveBeenCalledWith(
        expect.objectContaining({ spaceID: 'space1', contactID: 'c1' }),
      );
      expect(save.success).toHaveBeenCalled();
    });
  });

  describe('deleteContact', () => {
    beforeEach(() =>
      setContact({ id: 'c1', brief: { title: 'Bob' }, space: { id: 'space1' } }),
    );

    it('aborts when the confirm dialog is declined', () => {
      vi.stubGlobal('confirm', vi.fn(() => false));
      testable.deleteContact();
      expect(contactService.deleteContact).not.toHaveBeenCalled();
    });

    it('deletes and navigates back when confirmed', () => {
      vi.stubGlobal('confirm', vi.fn(() => true));
      testable.deleteContact();
      expect(contactService.deleteContact).toHaveBeenCalledWith(
        expect.objectContaining({ spaceID: 'space1', contactID: 'c1' }),
      );
      expect(navService.goBack).toHaveBeenCalledWith('/space/space1/contacts');
    });

    it('logs an error when delete fails', () => {
      contactService.deleteContact.mockReturnValue(
        throwError(() => new Error('boom')),
      );
      vi.stubGlobal('confirm', vi.fn(() => true));
      testable.deleteContact();
      expect(navService.goBack).not.toHaveBeenCalled();
    });
  });

  describe('watchItemChanges (ContactBasePage)', () => {
    it('errors when there is no contact id', () => {
      setContact({ id: '', space: { id: 'space1' } });
      const onErr = vi.fn();
      testable.watchItemChanges().subscribe({ next: vi.fn(), error: onErr });
      expect(onErr).toHaveBeenCalled();
      expect(contactService.watchContactById).not.toHaveBeenCalled();
    });

    it('watches the contact by id when present', () => {
      setContact({ id: 'c1', space: { id: 'space1' } });
      testable.watchItemChanges().subscribe({ next: vi.fn(), error: vi.fn() });
      expect(contactService.watchContactById).toHaveBeenCalledWith(
        expect.objectContaining({ id: 'space1' }),
        'c1',
      );
    });
  });

  describe('onSpaceIdChanged → watchSpaceContactusEntry', () => {
    it('fills the contact brief from the space briefs when missing a dbo', () => {
      const brief = { type: 'person', names: { full: 'Bob' } };
      const contactusSpace = TestBed.inject(
        ContactusSpaceService,
      ) as unknown as { watchContactBriefs: ReturnType<typeof vi.fn> };
      contactusSpace.watchContactBriefs.mockReturnValue(
        of([{ id: 'c1', brief }]),
      );
      setContact({ id: 'c1', space: { id: 'space1' } });
      testable.onSpaceIdChanged();
      expect(testable.$item().brief).toEqual(brief);
    });
  });
});

@Component({ selector: 'sneat-contact-details', template: 'Contact details' })
class ContactDetailsStub {
  readonly $contact = input<unknown>();
  readonly $space = input<unknown>();
  readonly showNameEditor = input<boolean>();
  readonly displayName = input<string>();
  tab = 'peers';
}

@Component({ selector: 'sneat-test-contact-budget', template: 'Budget for {{ contactRef().contactID }}' })
class ContactBudgetStub {
  readonly contactRef = input.required<IContactProfileRef>();
}

describe('ContactPageComponent editor integration', () => {
  const profile: IContactProfile = {
    id: 'alice', title: 'Alice Adams', firstName: 'Alice', lastName: 'Adams', nickname: '',
    spaceID: 'house_one', spaceTitle: 'Household', revision: 3,
  };

  function setup(withBudget = false, routed = false, initiallyPopulated = false) {
    const getContactProfile = vi.fn(() => of(profile));
    const saveContactProfile = vi.fn();
    const routeParams = new BehaviorSubject(convertToParamMap(initiallyPopulated
      ? { spaceType: 'group', spaceID: profile.spaceID, contactID: profile.id }
      : {}));
    const contactDocuments = new Map<string, Subject<unknown>>();
    const contactBriefs = new Map<string, Subject<unknown[]>>();
    const watchContactById = vi.fn((space: { id: string }, id: string) => {
      const doc = new Subject<unknown>();
      contactDocuments.set(space.id + '/' + id, doc);
      return doc;
    });
    TestBed.configureTestingModule({
      imports: [ContactPageComponent],
      providers: [
        provideContactusMocks(),
        provideIonicAngular(),
        { provide: SpaceService, useValue: { watchSpace: () => NEVER } },
        ...(routed ? [
          { provide: ActivatedRoute, useValue: {
            paramMap: routeParams,
            queryParamMap: of(convertToParamMap({})),
            queryParams: of({}),
            params: of({}),
            snapshot: { paramMap: routeParams.value, queryParamMap: convertToParamMap({}) },
          } },
          { provide: ContactusSpaceService, useValue: {
            watchContactBriefs: (spaceID: string) => {
              const briefs = new Subject<unknown[]>();
              contactBriefs.set(spaceID, briefs);
              return briefs;
            },
          } },
        ] : []),
        { provide: ContactService, useValue: { getContactProfile, saveContactProfile, watchContactById } },
        { provide: SneatNavService, useValue: { goBack: vi.fn() } },
        ...(withBudget ? [{ provide: CONTACT_BUDGET_SECTION, useValue: ContactBudgetStub }] : []),
      ],
    }).overrideComponent(ContactPageComponent, {
      remove: { imports: [ContactDetailsComponent, ContactusServicesModule, SpaceServiceModule] },
      add: { imports: [ContactDetailsStub] },
    });

    const fixture = TestBed.createComponent(ContactPageComponent);
    const page = fixture.componentInstance as unknown as ITestable;
    fixture.detectChanges();
    const element = fixture.nativeElement as HTMLElement;
    const setSpace = (title: string, id = profile.spaceID) => page.$spaceRef.set({ id, brief: { title } });
    const setContact = (
      id: string, firstName: string, v: number, spaceID = profile.spaceID,
      status = 'active', roles: readonly string[] = [],
    ) => {
      page.$item.set({
        id,
        space: { id: spaceID },
        dbo: { type: 'person', status, roles, names: { firstName, lastName: 'Adams' }, v },
      });
      fixture.detectChanges();
    };
    if (!routed) {
      setSpace(profile.spaceTitle);
      setContact('alice', 'Alice', 3);
    }
    const navigate = (spaceID: string, contactID: string) => {
      routeParams.next(convertToParamMap({ spaceType: 'group', spaceID, contactID }));
      fixture.detectChanges();
    };

    const editor = () =>
      fixture.debugElement.query(By.directive(ContactProfileEditorComponent))?.componentInstance as ContactProfileEditorComponent | undefined;
    const budget = () =>
      fixture.debugElement.query(By.directive(ContactBudgetStub))?.componentInstance as ContactBudgetStub | undefined;
    const openEditor = () => {
      const edit = Array.from(element.querySelectorAll('ion-button')).find((button) => button.textContent?.trim() === 'Edit');
      expect(edit).toBeDefined();
      (edit as HTMLElement).click();
      fixture.detectChanges();
      expect(editor()).toBeDefined();
    };
    return {
      fixture, element, editor, budget, openEditor, setContact, setSpace, getContactProfile,
      saveContactProfile, navigate, contactDocuments, contactBriefs, watchContactById,
    };
  }

  it('loads only on Edit, cancels and restores focus, and has an optional budget section', async () => {
    const { budget, editor, element, fixture, getContactProfile, openEditor, saveContactProfile } = setup();
    expect(budget()).toBeUndefined();
    expect(getContactProfile).not.toHaveBeenCalled();
    const status = element.querySelector('[role=status]');
    openEditor();
    expect(getContactProfile).toHaveBeenCalledExactlyOnceWith({ spaceID: profile.spaceID, contactID: profile.id });
    const focus = vi.spyOn(HTMLElement.prototype, 'focus');
    editor()?.cancelled.emit();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(editor()).toBeUndefined();
    expect(saveContactProfile).not.toHaveBeenCalled();
    expect(element.querySelector('[role=status]')).toBe(status);
    expect(focus.mock.instances.some((target) =>
      target.matches('button, ion-title [tabindex="-1"]'),
    )).toBe(true);
    focus.mockRestore();
  });

  it('keeps the budget reference stable across Space updates and resets the editor on a contact change', () => {
    const { budget, editor, fixture, getContactProfile, openEditor, setContact, setSpace } = setup(true);
    const firstRef = budget()?.contactRef();
    expect(firstRef).toEqual({ spaceID: profile.spaceID, contactID: profile.id });
    setSpace('Updated household');
    fixture.detectChanges();
    expect(budget()?.contactRef()).toBe(firstRef);
    openEditor();
    expect(budget()).toBeUndefined();
    setSpace('Household');
    fixture.detectChanges();
    expect(getContactProfile).toHaveBeenCalledTimes(1);

    setContact('bob', 'Bob', 3);
    expect(editor()).toBeUndefined();
    expect(budget()?.contactRef().contactID).toBe('bob');
    setContact('alice', 'Alice', 3);
    expect(editor()).toBeUndefined();
    expect(getContactProfile).toHaveBeenCalledTimes(1);
  });

  it('waits for the matching document before exposing a budget reference after a Space switch', () => {
    const { budget, fixture, setContact, setSpace } = setup(true);
    expect(budget()?.contactRef()).toEqual({ spaceID: profile.spaceID, contactID: profile.id });
    setSpace('Another household', 'house_two');
    fixture.detectChanges();
    expect(budget()).toBeUndefined();
    setContact('alice', 'Alice', 2, 'house_two');
    expect(budget()?.contactRef()).toEqual({ spaceID: 'house_two', contactID: profile.id });
  });

  it.each([
    ['archived', []],
    ['active', ['excluded']],
    ['active', ['ex-member']],
  ])('does not open either editor for a %s person with roles %j', (status, roles) => {
    const { editor, element, fixture, getContactProfile, setContact } = setup();
    setContact('alice', 'Alice', 3, profile.spaceID, status, roles);
    expect(Array.from(element.querySelectorAll('ion-button'), (button) => button.textContent?.trim()))
      .not.toContain('Edit');
    expect(fixture.debugElement.query(By.directive(ContactDetailsStub)).componentInstance.showNameEditor()).toBe(false);
    (fixture.componentInstance as unknown as { editContact(): void }).editContact();
    fixture.detectChanges();
    expect(editor()).toBeUndefined();
    expect(getContactProfile).not.toHaveBeenCalled();
  });

  it('reports loading and a missing document on an initially populated route', () => {
    const { budget, element, fixture, contactDocuments, contactBriefs, watchContactById } = setup(true, true, true);
    expect(element.textContent).toContain('Loading contact…');
    expect(watchContactById).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: profile.spaceID }), profile.id,
    );

    const document = contactDocuments.get('house_one/alice');
    document?.next({ id: 'alice', space: { id: 'house_one' }, brief: null, dbo: null });
    contactBriefs.get('house_one')?.next([
      { id: 'alice', brief: { type: 'person', names: { firstName: 'Old directory name' } } },
    ]);
    fixture.detectChanges();
    expect(element.querySelector('[role=alert]')?.textContent).toContain('This contact is no longer available.');
    expect(element.textContent).not.toContain('Old directory name');
    expect(budget()).toBeUndefined();
    expect(document?.observed).toBe(true);
  });

  it('clears seeded details and closes an open editor when the live read is denied', () => {
    const previousState = history.state;
    const dbo = { type: 'person', status: 'active', names: { firstName: 'Seeded Name' }, v: 3 };
    try {
      history.replaceState({ contact: { id: 'alice', space: { id: 'house_one' }, dbo } }, '');
      const { budget, editor, element, fixture, contactDocuments, openEditor } = setup(true, true, true);
      expect(element.textContent).toContain('Seeded Name');
      expect(budget()).toBeDefined();
      openEditor();

      const focus = vi.spyOn(HTMLElement.prototype, 'focus');
      try {
        contactDocuments.get('house_one/alice')?.error({ code: 'permission-denied' });
        fixture.detectChanges();
        const feedback = element.querySelector('[role=alert]');
        expect(feedback?.textContent).toContain('You do not have access to this contact.');
        expect(focus.mock.instances).toContain(feedback);
        expect(element.textContent).not.toContain('Seeded Name');
        expect(element.querySelector('sneat-contact-details')).toBeNull();
        expect(editor()).toBeUndefined();
        expect(budget()).toBeUndefined();
      } finally {
        focus.mockRestore();
      }
    } finally {
      history.replaceState(previousState, '');
    }
  });

  it('offers an explicit retry after a transient watch failure', () => {
    const { element, fixture, contactDocuments, watchContactById } = setup(false, true, true);
    contactDocuments.get('house_one/alice')?.error({ code: 'unavailable' });
    fixture.detectChanges();
    expect(element.querySelector('[role=alert]')?.textContent).toContain('This contact could not be loaded.');
    expect(watchContactById).toHaveBeenCalledTimes(1);

    const retry = Array.from(element.querySelectorAll('ion-button')).find((button) => button.textContent?.trim() === 'Retry');
    expect(retry).toBeDefined();
    retry?.click();
    retry?.click();
    fixture.detectChanges();
    expect(watchContactById).toHaveBeenCalledTimes(2);
    expect(element.textContent).toContain('Loading contact…');
    contactDocuments.get('house_one/alice')?.next({
      id: 'alice', space: { id: 'house_one' },
      dbo: { type: 'person', status: 'active', names: { firstName: 'Alice' }, v: 3 },
    });
    fixture.detectChanges();
    expect(element.querySelector('[role=alert]')).toBeNull();
    expect(element.textContent).toContain('Contact details');
  });

  it('keeps the selected details tab through Edit, Cancel and Save for the same key', () => {
    const { editor, element, fixture, openEditor, setContact } = setup();
    const details = () => fixture.debugElement.query(By.directive(ContactDetailsStub)).componentInstance as ContactDetailsStub;
    const original = details();
    original.tab = 'locations';

    openEditor();
    const view = element.querySelector<HTMLElement>('.contact-details-view');
    expect(view?.hidden).toBe(true);
    expect(view?.inert).toBe(true);
    expect(details()).toBe(original);
    editor()?.cancelled.emit();
    fixture.detectChanges();
    expect(view?.hidden).toBe(false);
    expect(view?.inert).toBe(false);
    expect(details().tab).toBe('locations');

    openEditor();
    editor()?.saved.emit({ ...profile, revision: 4 });
    fixture.detectChanges();
    expect(details()).toBe(original);
    expect(details().tab).toBe('locations');

    setContact('bob', 'Bob', 3);
    expect(details()).not.toBe(original);
    expect(details().tab).toBe('peers');
  });

  it('starts a new watch and drops all former Space data when a reused route keeps the same contact ID', () => {
    const {
      budget, editor, element, fixture, navigate, contactDocuments, contactBriefs,
      getContactProfile, openEditor, watchContactById,
    } = setup(true, true);
    expect(element.querySelector('ion-menu-button')).not.toBeNull();

    const document = (spaceID: string, firstName: string) => ({
      id: 'alice',
      space: { id: spaceID },
      dbo: { type: 'person', status: 'active', names: { firstName }, v: 3 },
    });
    const details = () => fixture.debugElement.query(By.directive(ContactDetailsStub));
    const edit = () => Array.from(element.querySelectorAll('ion-button'), (button) => button.textContent?.trim());

    navigate('house_one', 'alice');
    const first = contactDocuments.get('house_one/alice');
    first?.next(document('house_one', 'House One Name'));
    fixture.detectChanges();
    expect(budget()?.contactRef()).toEqual({ spaceID: 'house_one', contactID: 'alice' });
    expect(element.querySelector('ion-title')?.textContent).toContain('House One Name');

    // The same route does not create another listener; changing only the Space does.
    navigate('house_one', 'alice');
    expect(watchContactById).toHaveBeenCalledTimes(1);
    openEditor();
    navigate('house_two', 'alice');
    expect(editor()).toBeUndefined();
    expect(first?.observed).toBe(false);
    expect(watchContactById.mock.calls.map(([space, id]) => [space.id, id]))
      .toEqual([['house_one', 'alice'], ['house_two', 'alice']]);
    expect(details()).toBeNull();
    expect(budget()).toBeUndefined();
    expect(edit()).not.toContain('Edit');
    expect(element.querySelector('ion-menu-button')).not.toBeNull();

    contactBriefs.get('house_two')?.next([
      { id: 'alice', brief: { type: 'person', names: { firstName: 'House Two Directory' } } },
    ]);
    first?.next(document('house_one', 'Stale One Name'));
    fixture.detectChanges();
    expect(element.querySelector('ion-title')?.textContent).toContain('House Two Directory');
    expect(details().componentInstance.$contact().dbo).toBeUndefined();
    expect(budget()).toBeUndefined();
    expect(edit()).not.toContain('Edit');

    contactDocuments.get('house_two/alice')?.next(document('house_two', 'House Two Name'));
    fixture.detectChanges();
    expect(element.querySelector('ion-title')?.textContent).toContain('House Two Name');
    expect(details().componentInstance.$contact().space.id).toBe('house_two');
    expect(budget()?.contactRef()).toEqual({ spaceID: 'house_two', contactID: 'alice' });
    openEditor();
    expect(getContactProfile.mock.calls).toEqual([
      [{ spaceID: 'house_one', contactID: 'alice' }],
      [{ spaceID: 'house_two', contactID: 'alice' }],
    ]);
  });

  it('keeps the generic fallback in the header without overriding the details fallback', () => {
    const { editor, element, fixture, openEditor } = setup();
    openEditor();
    editor()?.saved.emit({
      ...profile, firstName: '', lastName: '', nickname: '', title: 'Contact',
      hasRetainedName: true, revision: 4,
    });
    fixture.detectChanges();
    expect(element.querySelector('ion-title')?.textContent).toContain('Contact');
    expect(fixture.debugElement.query(By.directive(ContactDetailsStub)).componentInstance.displayName()).toBe('');
  });

  it('announces a save when the live document arrived before the save response', () => {
    const { editor, element, fixture, openEditor, setContact } = setup();
    const status = element.querySelector('[role=status]');
    openEditor();
    setContact('alice', 'Alix', 5);
    editor()?.saved.emit({ ...profile, firstName: 'Alicia', title: 'Alicia Adams', revision: 4 });
    fixture.detectChanges();
    expect(element.querySelector('ion-title')?.textContent).toContain('Alix Adams');
    expect(status?.textContent).toBe('Contact saved.');
    openEditor();
    expect(status?.textContent).toBe('');
  });

  it('shows the saved title only while the live document catches up', () => {
    const { editor, element, fixture, getContactProfile, openEditor, setContact } = setup(true);
    const status = element.querySelector('[role=status]');
    const title = element.querySelector('ion-title');
    openEditor();
    editor()?.saved.emit({ ...profile, firstName: 'Alicia', title: 'Alicia Adams', revision: 4 });
    fixture.detectChanges();
    expect(editor()).toBeUndefined();
    expect(status?.textContent).toBe('Contact saved.');
    expect(title?.textContent).toContain('Alicia Adams');

    openEditor();
    editor()?.cancelled.emit();
    fixture.detectChanges();
    expect(title?.textContent).toContain('Alicia Adams');

    setContact('alice', 'Alicia', 4);
    expect(status?.textContent).toBe('');
    expect(title?.textContent).toContain('Alicia Adams');
    setContact('alice', 'Alix', 5);
    expect(title?.textContent).toContain('Alix Adams');
    expect(getContactProfile).toHaveBeenCalledTimes(2);

    openEditor();
    editor()?.saved.emit({ ...profile, firstName: 'Pending', title: 'Pending Adams', revision: 6 });
    fixture.detectChanges();
    expect(status?.textContent).toBe('Contact saved.');
    setContact('bob', 'Bob', 3);
    expect(status?.textContent).toBe('');
    expect(title?.textContent).toContain('Bob Adams');
    setContact('alice', 'Alix', 5);
    expect(status?.textContent).toBe('');
    expect(title?.textContent).toContain('Alix Adams');
  });
});
