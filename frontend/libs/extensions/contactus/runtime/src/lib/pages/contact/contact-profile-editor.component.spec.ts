import { HttpErrorResponse } from '@angular/common/http';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideIonicAngular } from '@ionic/angular';
import { of, Subject, throwError } from 'rxjs';
import { IContactProfile } from '../../services/contact-profile';
import { ContactService } from '../../services/contact-service';
import { ContactProfileEditorComponent } from './contact-profile-editor.component';

const profile: IContactProfile = {
  id: 'alice',
  title: 'Alice (Al) Adams',
  spaceID: 'house_one',
  spaceTitle: 'Household',
  firstName: 'Alice',
  lastName: 'Adams',
  nickname: 'Al',
  revision: 3,
};

describe(ContactProfileEditorComponent.name, () => {
  function setup(realControls = false) {
    const getContactProfile = vi.fn().mockReturnValue(of(profile));
    const saveContactProfile = vi.fn().mockReturnValue(of(profile));
    TestBed.configureTestingModule({
      imports: [ContactProfileEditorComponent],
      providers: [
        { provide: ContactService, useValue: { getContactProfile, saveContactProfile } },
        ...(realControls ? [provideIonicAngular()] : []),
      ],
    });
    if (!realControls) {
      TestBed.overrideComponent(ContactProfileEditorComponent, {
        set: {
          imports: [],
          schemas: [CUSTOM_ELEMENTS_SCHEMA],
        },
      });
    }
    const fixture = TestBed.createComponent(ContactProfileEditorComponent);
    fixture.componentRef.setInput('contactRef', {
      spaceID: profile.spaceID,
      contactID: profile.id,
    });
    const saved = vi.fn();
    const cancelled = vi.fn();
    fixture.componentInstance.saved.subscribe(saved);
    fixture.componentInstance.cancelled.subscribe(cancelled);
    const element = fixture.nativeElement as HTMLElement;
    const click = (name: string) => {
      const button = Array.from(element.querySelectorAll<HTMLElement>('ion-button')).find(
        (item) => item.textContent?.trim() === name || item.getAttribute('aria-label') === name,
      );
      expect(button).toBeDefined();
      button?.click();
      fixture.detectChanges();
    };
    const setName = (index: number, value: string) => {
      element.querySelectorAll('ion-input')[index].dispatchEvent(
        new CustomEvent('ionInput', { detail: { value } }),
      );
      fixture.detectChanges();
    };
    const review = () => {
      element.querySelector('form')?.dispatchEvent(
        new Event('submit', { bubbles: true, cancelable: true }),
      );
      fixture.detectChanges();
    };
    return {
      getContactProfile,
      saveContactProfile,
      saved,
      cancelled,
      fixture,
      element,
      click,
      setName,
      review,
    };
  }

  it('previews only changed fields and sends an explicit clear at Save', () => {
    const { click, element, fixture, getContactProfile, review, saved, saveContactProfile, setName } = setup();
    fixture.detectChanges();
    expect(getContactProfile.mock.calls).toEqual([
      [{ spaceID: 'house_one', contactID: 'alice' }],
    ]);
    setName(2, '  Baker  ');
    setName(3, '');
    review();
    expect(element.textContent).toContain('Before: Adams');
    expect(element.textContent).toContain('After: Baker');
    expect(element.textContent).toContain('Before: Al');
    expect(element.textContent).toContain('After: Empty');
    expect(element.textContent).toContain('Display name');
    expect(element.textContent).toContain('Before: Alice (Al) Adams');
    expect(element.textContent).toContain('After: Alice Baker');
    expect(element.textContent).not.toContain('First name');
    expect(saveContactProfile).not.toHaveBeenCalled();
    click('Save changes');
    expect(saveContactProfile.mock.calls).toEqual([
      [{
        spaceID: 'house_one',
        contactID: 'alice',
        expectedRevision: 3,
        changes: { lastName: 'Baker', nickname: '' },
      }],
    ]);
    expect(saved).toHaveBeenCalledWith(profile);
  });

  it('preserves an existing display name while editing its components with Ionic controls', async () => {
    const { click, element, fixture, getContactProfile, review, saveContactProfile, setName } = setup(true);
    getContactProfile.mockReturnValueOnce(of({
      ...profile, firstName: '', lastName: '', nickname: '', fullName: 'Ada Lovelace', title: 'Ada Lovelace',
    }));
    fixture.detectChanges();
    await fixture.whenStable();
    const input = element.querySelector<HTMLElement & { label: string }>('ion-input');
    expect(input?.label).toBe('First name');
    expect(element.textContent).toContain('Full name sets the display name. Clear it to use the other names.');
    setName(0, 'Ada');
    review();
    expect(element.textContent).toContain('After: Ada');
    expect(element.textContent).toContain('The saved full name supplies the display name: Ada Lovelace.');
    expect(element.textContent).not.toContain('Display name');
    click('Save changes');
    expect(saveContactProfile).toHaveBeenCalledWith(
      expect.objectContaining({ changes: { firstName: 'Ada' } }),
    );
  });

  it('reviews a custom full name and then clearing a generated override', () => {
    const { click, fixture, getContactProfile, review, element, saveContactProfile, setName } = setup();
    getContactProfile.mockReturnValueOnce(of({
      ...profile, middleName: 'June', fullName: 'Alice June Adams', title: 'Alice June Adams',
    }));
    fixture.detectChanges();
    setName(4, 'A. J. Adams');
    review();
    expect(element.textContent).toContain('Before: Alice June Adams');
    expect(element.textContent).toContain('After: A. J. Adams');
    click('Back to edit');
    setName(1, 'Jane');
    setName(4, '');
    review();
    expect(element.textContent).toContain('After: Alice (Al) Jane Adams');
    click('Save changes');
    expect(saveContactProfile).toHaveBeenCalledWith(
      expect.objectContaining({ changes: { middleName: 'Jane', fullName: '' } }),
    );
  });

  it('uses the 50-unit names limit for changed fields and leaves legacy values editable', () => {
    const { click, fixture, getContactProfile, review, element, saveContactProfile, setName } = setup();
    getContactProfile.mockReturnValueOnce(of({ ...profile, lastName: 'x'.repeat(51) }));
    fixture.detectChanges();
    setName(4, '😀'.repeat(26));
    review();
    expect(element.textContent).toContain('Full name must be 50 characters or fewer.');
    expect(saveContactProfile).not.toHaveBeenCalled();
    setName(4, '😀'.repeat(25));
    review();
    click('Save changes');
    expect(saveContactProfile).toHaveBeenCalledWith(
      expect.objectContaining({ changes: { fullName: '😀'.repeat(25) } }),
    );
  });

  it('explains trimming a padded nickname only when the nickname was edited', () => {
    const { click, fixture, getContactProfile, review, element, saveContactProfile, setName } = setup();
    getContactProfile.mockReturnValueOnce(of({ ...profile, nickname: 'Al ', title: 'Alice (Al ) Adams' }));
    fixture.detectChanges();
    setName(0, 'Alicia');
    review();
    expect(element.textContent).not.toContain('Saving removes extra spaces');
    click('Back to edit');
    setName(3, 'Al');
    review();
    expect(element.textContent).toContain('Saving removes extra spaces');
    click('Save changes');
    expect(saveContactProfile).toHaveBeenCalledWith(
      expect.objectContaining({ changes: { firstName: 'Alicia', nickname: 'Al' } }),
    );
  });

  it('allows clearing editable fields only when another name will remain', () => {
    const { element, fixture, getContactProfile, review, saveContactProfile, setName } = setup();
    fixture.detectChanges();
    setName(0, '');
    setName(2, '');
    setName(3, '');
    review();
    expect(element.textContent).toContain('Keep at least one name.');
    expect(element.querySelector('form')).not.toBeNull();
    expect(saveContactProfile).not.toHaveBeenCalled();

    // Open a separate profile with a retained name (such as a middle name).
    getContactProfile.mockReturnValueOnce(of({ ...profile, hasRetainedName: true, fallbackTitle: 'Contact' }));
    fixture.destroy();
    const retained = TestBed.createComponent(ContactProfileEditorComponent);
    retained.componentRef.setInput('contactRef', { spaceID: profile.spaceID, contactID: profile.id });
    retained.detectChanges();
    const retainedElement = retained.nativeElement as HTMLElement;
    for (const input of retainedElement.querySelectorAll('ion-input')) {
      input.dispatchEvent(new CustomEvent('ionInput', { detail: { value: '' } }));
    }
    retainedElement.querySelector('form')?.dispatchEvent(new Event('submit', { cancelable: true }));
    retained.detectChanges();
    expect(retainedElement.textContent).toContain('After: Contact');
  });

  it('ignores legacy padding when deciding whether a field was edited', () => {
    const { click, fixture, getContactProfile, review, element, saveContactProfile, setName } = setup();
    getContactProfile.mockReturnValueOnce(of({ ...profile, firstName: 'Alice ' }));
    fixture.detectChanges();
    review();
    expect(element.querySelector('form')).not.toBeNull();
    setName(2, 'Tester');
    review();
    expect(element.textContent).not.toContain('First name');
    expect(element.textContent).toContain('Saving removes extra spaces');
    click('Save changes');
    expect(saveContactProfile).toHaveBeenCalledWith(
      expect.objectContaining({ changes: { lastName: 'Tester' } }),
    );
  });

  it('allows explicitly reviewing and repairing legacy padding without renaming the contact', () => {
    const { click, fixture, getContactProfile, review, element, saveContactProfile, setName } = setup();
    getContactProfile.mockReturnValueOnce(of({ ...profile, firstName: 'Alice ', title: 'Alice  (Al) Adams' }));
    fixture.detectChanges();
    setName(0, 'Alice');
    review();
    expect(element.textContent).toContain('Saving removes extra spaces');
    click('Save changes');
    expect(saveContactProfile).toHaveBeenCalledWith(
      expect.objectContaining({ changes: { firstName: 'Alice' } }),
    );
  });

  it('focuses the loading heading and a failed initial read', () => {
    const { fixture, getContactProfile, element } = setup();
    const pending = new Subject<IContactProfile>();
    getContactProfile.mockReturnValueOnce(pending);
    const focus = vi.spyOn(HTMLElement.prototype, 'focus');
    try {
      fixture.detectChanges();
      expect(focus.mock.instances).toContain(element.querySelector('#contact-profile-loading-title'));
      pending.error(new Error('offline'));
      fixture.detectChanges();
      expect(focus.mock.instances).toContain(element.querySelector('[role=alert]'));
    } finally {
      focus.mockRestore();
    }
  });

  it.each([
    [400, 'Check the names and review again.', true],
    [401, 'You no longer have permission to edit this contact.', false],
    [403, 'You no longer have permission to edit this contact.', false],
    [404, 'This contact is no longer available.', false],
  ])('does not present a repeat save for HTTP %i', (status, message, canEdit) => {
    const { click, element, fixture, review, saveContactProfile, setName } = setup();
    saveContactProfile.mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status })));
    fixture.detectChanges();
    setName(0, 'Alicia');
    review();
    click('Save changes');
    expect(element.querySelector('[role=alert]')?.textContent).toContain(message);
    const actions = Array.from(element.querySelectorAll('ion-button'), (button) => button.textContent?.trim());
    expect(actions).toEqual(canEdit ? ['Cancel', 'Back to edit'] : ['Cancel']);
  });

  it('emits cancellation from review without writing', () => {
    const { cancelled, click, fixture, review, saveContactProfile, setName } = setup();
    fixture.detectChanges();
    setName(0, 'Different');
    review();
    click('Cancel');
    expect(cancelled).toHaveBeenCalledTimes(1);
    expect(saveContactProfile).not.toHaveBeenCalled();
  });

  it('requires a new review after a stale save and preserves the draft', () => {
    const { click, element, fixture, getContactProfile, review, saved, saveContactProfile, setName } = setup();
    fixture.detectChanges();
    saveContactProfile.mockReturnValueOnce(
      throwError(() => new HttpErrorResponse({ status: 409 })),
    );
    setName(0, 'Alicia');
    review();
    const focus = vi.spyOn(HTMLElement.prototype, 'focus');
    try {
      click('Save changes');
      expect(element.textContent).toContain('This contact changed while you were editing');
      expect(focus.mock.instances).toContain(element.querySelector('[role=alert]'));
      expect(saved).not.toHaveBeenCalled();
    } finally {
      focus.mockRestore();
    }

    getContactProfile.mockReturnValueOnce(of({ ...profile, firstName: 'Alix', title: 'Alix (Al) Adams', revision: 4 }));
    click('Reload contact');
    expect(element.textContent).toContain('Edit contact');
    expect(saveContactProfile).toHaveBeenCalledTimes(1);
    review();
    expect(element.textContent).toContain('Before: Alix');
    expect(element.textContent).toContain('After: Alicia');
    click('Save changes');
    expect(saveContactProfile.mock.calls[1][0]).toMatchObject({
      expectedRevision: 4,
      changes: { firstName: 'Alicia' },
    });
  });

  it('retries failed reads and prevents duplicate writes during save', () => {
    const { click, element, fixture, getContactProfile, review, saveContactProfile, setName } = setup();
    getContactProfile.mockReturnValueOnce(throwError(() => new Error('offline')));
    fixture.detectChanges();
    expect(element.textContent).toContain('Contact details could not be loaded.');
    click('Retry');
    const pending = new Subject<IContactProfile>();
    saveContactProfile.mockReturnValueOnce(pending);
    setName(0, '<b>Name</b>');
    review();
    expect(element.textContent).toContain('<b>Name</b>');
    expect(element.querySelector('b')).toBeNull();
    click('Save changes');
    click('Saving…');
    expect(saveContactProfile).toHaveBeenCalledTimes(1);
    pending.error(new Error('offline'));
    fixture.detectChanges();
    expect(element.textContent).toContain('Changes could not be saved.');
    click('Save changes');
    expect(saveContactProfile).toHaveBeenCalledTimes(2);
  });
});
