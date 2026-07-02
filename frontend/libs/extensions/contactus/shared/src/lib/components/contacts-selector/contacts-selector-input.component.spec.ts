import { ComponentFixture, TestBed, waitForAsync } from '@angular/core/testing';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ErrorLogger } from '@sneat/core';
import { ModalController } from '@ionic/angular/standalone';
import { ContactsSelectorService } from './contacts-selector.service';

import { ContactsSelectorInputComponent } from './contacts-selector-input.component';

describe('ContactsSelectorInputComponent', () => {
  let component: ContactsSelectorInputComponent;
  let fixture: ComponentFixture<ContactsSelectorInputComponent>;

  beforeEach(waitForAsync(async () => {
    await TestBed.configureTestingModule({
      imports: [ContactsSelectorInputComponent],
      providers: [
        {
          provide: ErrorLogger,
          useValue: {
            logError: vi.fn(),
            logErrorHandler: vi.fn(() => vi.fn()),
          },
        },
        {
          provide: ContactsSelectorService,
          useValue: { selectMultipleContacts: vi.fn().mockResolvedValue([]) },
        },
        {
          provide: ModalController,
          useValue: { create: vi.fn(), dismiss: vi.fn() },
        },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(ContactsSelectorInputComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  }));

  beforeEach(() => {
    fixture = TestBed.createComponent(ContactsSelectorInputComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('$space', { id: 'test-space' });
    fixture.componentRef.setInput('$contacts', []);
    fixture.componentRef.setInput('$selectedContacts', []);
    fixture.detectChanges();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const c = () => component as any;
  const stop = () =>
    ({ stopPropagation: vi.fn(), preventDefault: vi.fn() }) as unknown as Event;

  it('$hasSelectedContacts and selectedContactID reflect the selection', () => {
    expect(c().$hasSelectedContacts()).toBe(false);
    expect(component.selectedContactID).toBeUndefined();
    fixture.componentRef.setInput('$selectedContacts', [
      { id: 'c1', brief: {}, space: { id: 's1' } },
    ]);
    fixture.detectChanges();
    expect(c().$hasSelectedContacts()).toBe(true);
    expect(component.selectedContactID).toBe('c1');
  });

  it('$contactsWithSpace adds the space to each contact', () => {
    fixture.componentRef.setInput('$contacts', [{ id: 'c1', brief: {} }]);
    fixture.detectChanges();
    expect(c().$contactsWithSpace()).toEqual([
      expect.objectContaining({ id: 'c1', space: { id: 'test-space' } }),
    ]);
  });

  it('onRemoveMember / onSelectedMembersChanged / clear emit', () => {
    const remove = vi.spyOn(component.removeMember, 'emit');
    const changed = vi.spyOn(component.selectedContactsChange, 'emit');
    component.onRemoveMember({ id: 'c1' } as never);
    expect(remove).toHaveBeenCalledWith({ id: 'c1' });
    component.onSelectedMembersChanged([{ id: 'c2' } as never]);
    expect(changed).toHaveBeenCalledWith([{ id: 'c2' }]);
    c().clear();
    expect(changed).toHaveBeenCalledWith([]);
  });

  const selectorService = () =>
    TestBed.inject(ContactsSelectorService) as unknown as {
      selectMultipleContacts: ReturnType<typeof vi.fn>;
    };

  it('selectContacts opens the selector on an empty space and passes the space context to the add handler', () => {
    // Regression for the two empty-space bugs: on a space with no selected
    // contacts the Add action must still open the selector (issue #1) and must
    // forward the space context to the modal (issue #2). The space now comes
    // from the `$space` input, not the never-set `$contactusSpace` signal.
    expect(c().$hasSelectedContacts()).toBe(false); // empty selection
    c().selectContacts(stop());
    const svc = selectorService();
    expect(svc.selectMultipleContacts).toHaveBeenCalledTimes(1);
    const options = svc.selectMultipleContacts.mock.calls[0][0];
    // The modal requires `componentProps.space` to watch the space's contacts.
    expect(options.componentProps).toEqual({ space: { id: 'test-space' } });
    expect(options.selectedItems).toEqual([]);
  });

  it('selectContacts also forwards the space context when a selection exists', () => {
    fixture.componentRef.setInput('$selectedContacts', [
      { id: 'c1', brief: {}, space: { id: 'test-space' } },
    ]);
    fixture.detectChanges();
    c().selectContacts(stop());
    const svc = selectorService();
    expect(svc.selectMultipleContacts).toHaveBeenCalledTimes(1);
    const options = svc.selectMultipleContacts.mock.calls[0][0];
    expect(options.componentProps).toEqual({ space: { id: 'test-space' } });
    expect(options.selectedItems).toEqual([
      { id: 'c1', brief: {}, space: { id: 'test-space' } },
    ]);
  });
});
