import { Component, CUSTOM_ELEMENTS_SCHEMA, signal } from '@angular/core';
import { CONTACT_SERVICE } from '@sneat/extension-contactus-contract';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { AlertButton, AlertController } from '@ionic/angular';
import { ErrorLogger } from '@sneat/core';

import { ContactsListItemComponent } from './contacts-list-item.component';
import { SpaceNavService } from '@sneat/space-services';
import { of } from 'rxjs';

describe('ContactListItemComponent', () => {
  let component: ContactsListItemComponent;
  let fixture: ComponentFixture<MockComponent>;

  @Component({
    selector: 'sneat-mock-component',
    template:
      '<sneat-contacts-list-item [$contact]="contact()" [$space]="space"/>',
    imports: [ContactsListItemComponent],
    standalone: true,
  })
  class MockComponent {
    contact = signal<{ id: string; brief: object }>({
      id: 'test-contact',
      brief: {},
    });
    space = { id: 'test-space' };
  }

  const present = vi.fn();
  const createAlert = vi.fn();

  beforeEach(async () => {
    present.mockReset().mockResolvedValue(undefined);
    createAlert.mockReset().mockResolvedValue({ present });
    await TestBed.configureTestingModule({
      imports: [MockComponent],
      providers: [
        {
          provide: SpaceNavService,
          useValue: {
            navigateForwardToSpacePage: vi.fn(() => Promise.resolve(true)),
          },
        },
        { provide: CONTACT_SERVICE, useValue: { setContactsStatus: vi.fn() } },
        { provide: AlertController, useValue: { create: createAlert } },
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
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(MockComponent);
    component = fixture.debugElement.children[0].componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const c = () => component as any;
  const stop = () =>
    ({
      stopPropagation: vi.fn(),
      preventDefault: vi.fn(),
      detail: { checked: true },
    }) as unknown as CustomEvent;

  it('hideRole hides configured and excluded roles', () => {
    expect(component.hideRole('owner')).toBe(true);
    component.excludeRole = 'buyer' as never;
    expect(component.hideRole('buyer')).toBe(true);
    expect(component.hideRole('tenant')).toBe(false);
  });

  it('checkboxChanged emits the checked args', () => {
    const emit = vi.spyOn(component.checkChange, 'emit');
    c().checkboxChanged(stop());
    expect(emit).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'test-contact', checked: true }),
    );
  });

  it('contactClicked navigates to the contact page', () => {
    component.contactClicked()(stop(), { id: 'c1' } as never);
    expect(
      (
        TestBed.inject(SpaceNavService) as unknown as {
          navigateForwardToSpacePage: ReturnType<typeof vi.fn>;
        }
      ).navigateForwardToSpacePage,
    ).toHaveBeenCalledWith(expect.anything(), 'contact/c1', expect.anything());
  });

  describe('archiveContact', () => {
    const archived = {
      status: 'archived',
      spaceID: 'test-space',
      contactIDs: ['test-contact'],
    };

    const setUp = (brief: object) => {
      const { setContactsStatus } = TestBed.inject(
        CONTACT_SERVICE,
      ) as unknown as { setContactsStatus: ReturnType<typeof vi.fn> };
      setContactsStatus.mockReturnValue(of(undefined));
      fixture.componentInstance.contact.set({ id: 'test-contact', brief });
      fixture.detectChanges();
      expect(component.$contact().brief).toBe(brief);
      return setContactsStatus;
    };

    const tapArchive = async () => {
      fixture.nativeElement.querySelector('ion-item-option').click();
      await fixture.whenStable();
    };

    const alertButton = (text: string): AlertButton =>
      createAlert.mock.calls[0][0].buttons.find(
        (b: AlertButton) => b.text === text,
      );

    const member = { title: 'Anna', userID: 'u1', roles: ['member'] };

    const losesAccess =
      'They will lose access to this Space. Restoring them later does not give it back. ';
    const contactsUnder =
      'Contacts listed under them are archived too and lose any access.';

    it.each([
      ['a member with a user', member, losesAccess + contactsUnder],
      [
        'a user without the member role',
        { title: 'Anna', userID: 'u1', roles: [] },
        losesAccess + contactsUnder,
      ],
      [
        'a member with no user',
        { title: 'Anna', roles: ['member'] },
        contactsUnder,
      ],
      ['a contact with no user and no roles', { title: 'Anna' }, contactsUnder],
    ])('asks before archiving %s', async (_, brief, message) => {
      const setContactsStatus = setUp(brief);
      await tapArchive();
      expect(createAlert).toHaveBeenCalledExactlyOnceWith(
        expect.objectContaining({ header: 'Archive Anna?', message }),
      );
      expect(present).toHaveBeenCalledOnce();
      expect(setContactsStatus).not.toHaveBeenCalled();

      alertButton('Archive').handler?.(undefined);
      expect(setContactsStatus).toHaveBeenCalledExactlyOnceWith(archived);
    });

    it('sends nothing on Cancel', async () => {
      const setContactsStatus = setUp(member);
      await tapArchive();
      const cancel = alertButton('Cancel');
      expect(cancel.role).toBe('cancel');
      cancel.handler?.(undefined);
      expect(setContactsStatus).not.toHaveBeenCalled();
    });

    it('sends nothing when the question cannot be shown', async () => {
      const setContactsStatus = setUp(member);
      createAlert.mockRejectedValue(new Error('no alert'));
      await tapArchive();
      expect(TestBed.inject(ErrorLogger).logError).toHaveBeenCalled();
      expect(setContactsStatus).not.toHaveBeenCalled();
    });
  });
});
