import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ErrorLogger } from '@sneat/core';
import { Subject, throwError } from 'rxjs';

import { ContactsPageComponent } from './contacts-page.component';
import { provideContactusMocks } from '../../testing/test-utils';

describe('ContactsPageComponent', () => {
  let component: ContactsPageComponent;
  let fixture: ComponentFixture<ContactsPageComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ContactsPageComponent],
      providers: [provideContactusMocks()],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(ContactsPageComponent, {
        set: { imports: [], providers: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(ContactsPageComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  type Testable = {
    $role: { set(v: unknown): void };
    $allContacts: { set(v: unknown): void };
    $pageTitle(): string;
    $titleIcon(): string;
    $selectedContacts(): unknown;
    onRoleChanged(r?: string): void;
    sendCommand(e: Event, name: string): void;
    command: { next: ReturnType<typeof vi.fn> };
  };
  const t = () => component as unknown as Testable;

  describe('$pageTitle / $titleIcon', () => {
    it('defaults to Contacts with the index icon', () => {
      t().$role.set(undefined);
      expect(t().$pageTitle()).toBe('Contacts');
      expect(t().$titleIcon()).toBe('📇');
    });

    it('derives a role-specific title and icon', () => {
      t().$role.set('tenant');
      expect(t().$pageTitle()).toContain('Tenant');
      expect(t().$titleIcon()).toBe('🤠');
      t().$role.set('landlord');
      expect(t().$titleIcon()).toBe('🤴');
      t().$role.set('applicant');
      expect(t().$titleIcon()).toBe('🤔');
    });
  });

  describe('$selectedContacts', () => {
    it('returns only checked contacts', () => {
      t().$allContacts.set([
        { id: 'a', isChecked: true },
        { id: 'b', isChecked: false },
      ]);
      expect(t().$selectedContacts()).toEqual([{ id: 'a', isChecked: true }]);
    });
  });

  describe('onRoleChanged', () => {
    it('updates the role signal and rewrites the url query', () => {
      const replaceState = vi.spyOn(history, 'replaceState');
      t().onRoleChanged('landlord');
      expect(t().$role()).toBe('landlord');
      expect(replaceState).toHaveBeenCalled();
    });
  });

  describe('sendCommand', () => {
    it('pushes a named command with the event', () => {
      const next = vi.spyOn(t().command, 'next');
      const event = new Event('click');
      t().sendCommand(event, 'refresh' as never);
      expect(next).toHaveBeenCalledWith({ name: 'refresh', event });
    });
  });

  it('ngOnDestroy completes the command subject', () => {
    const complete = vi.spyOn(t().command, 'complete');
    component.ngOnDestroy();
    expect(complete).toHaveBeenCalled();
  });

  it('$selectedContacts is undefined before contacts load', () => {
    expect(t().$selectedContacts()).toBeUndefined();
  });

  it('keeps watching the contacts of the space it shows, one space at a time', async () => {
    const { mockContactusSpaceService } =
      await import('../../testing/test-utils');
    const contacts1$ = new Subject<{ id: string; brief: object }[]>();
    const contacts2$ = new Subject<{ id: string; brief: object }[]>();
    // Once-only, so the shared mock is left as other tests expect it.
    mockContactusSpaceService.watchContactBriefs
      .mockReturnValueOnce(contacts1$ as never)
      .mockReturnValueOnce(contacts2$ as never);
    const setSpace = (id: string) => {
      (
        component as unknown as {
          setSpaceContext(s: { id: string; type: string }): void;
        }
      ).setSpaceContext({ id, type: 'company' });
      TestBed.tick();
    };
    const shownIDs = () =>
      (component as unknown as { $allContacts(): { id: string }[] })
        .$allContacts()
        ?.map((c) => c.id);

    setSpace('s1');
    expect(mockContactusSpaceService.watchContactBriefs).toHaveBeenCalledWith(
      's1',
    );
    // A watch ended by the replayed space ID would ignore this emission.
    contacts1$.next([{ id: 'bob', brief: { title: 'Bob' } }]);
    expect(shownIDs()).toEqual(['bob']);
    expect(contacts1$.observed).toBe(true);

    setSpace('s2');
    // The first space's watch ends, and its contacts are not shown for s2.
    expect(contacts1$.observed).toBe(false);
    expect(shownIDs()).toBeUndefined();
    contacts2$.next([{ id: 'carol', brief: { title: 'Carol' } }]);
    expect(shownIDs()).toEqual(['carol']);
  });

  it('reports a failed contacts watch and still loads the next space', async () => {
    const { mockContactusSpaceService } =
      await import('../../testing/test-utils');
    const contacts2$ = new Subject<{ id: string; brief: object }[]>();
    mockContactusSpaceService.watchContactBriefs
      .mockReturnValueOnce(throwError(() => new Error('denied')) as never)
      .mockReturnValueOnce(contacts2$ as never);
    const setSpace = (id: string) => {
      (
        component as unknown as {
          setSpaceContext(s: { id: string; type: string }): void;
        }
      ).setSpaceContext({ id, type: 'company' });
      TestBed.tick();
    };
    const errorLogger = TestBed.inject(ErrorLogger);
    setSpace('s1');
    expect(errorLogger.logError).toHaveBeenCalledWith(
      expect.any(Error),
      'Failed to load contacts',
    );
    setSpace('s2');
    expect(contacts2$.observed).toBe(true);
    contacts2$.next([{ id: 'carol', brief: { title: 'Carol' } }]);
    expect(
      (component as unknown as { $allContacts(): { id: string }[] })
        .$allContacts()
        ?.map((c) => c.id),
    ).toEqual(['carol']);
  });
});
