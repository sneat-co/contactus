import { HttpErrorResponse } from '@angular/common/http';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { IContactProfile } from '../../services/contact-profile';
import { ContactService } from '../../services/contact-service';
import { ContactProfileEditorComponent } from './contact-profile-editor.component';

const profile: IContactProfile = {
  id: 'alice',
  title: 'Alice Adams',
  spaceID: 'house_one',
  spaceTitle: 'Household',
  isChild: false,
  firstName: 'Alice',
  lastName: 'Adams',
  nickname: 'Al',
  revision: 3,
};

describe(ContactProfileEditorComponent.name, () => {
  function setup() {
    const getContactProfile = vi.fn().mockReturnValue(of(profile));
    const saveContactProfile = vi.fn().mockReturnValue(of(profile));
    TestBed.configureTestingModule({
      imports: [ContactProfileEditorComponent],
      providers: [
        { provide: ContactService, useValue: { getContactProfile, saveContactProfile } },
      ],
    }).overrideComponent(ContactProfileEditorComponent, {
      set: {
        imports: [],
        schemas: [CUSTOM_ELEMENTS_SCHEMA],
      },
    });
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
        (item) => item.textContent?.trim() === name,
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
    setName(1, '  Baker  ');
    setName(2, '');
    review();
    expect(element.textContent).toContain('Before: Adams');
    expect(element.textContent).toContain('After: Baker');
    expect(element.textContent).toContain('Before: Al');
    expect(element.textContent).toContain('After: Empty');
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
    click('Save changes');
    expect(element.textContent).toContain('This contact changed while you were editing');
    expect(saved).not.toHaveBeenCalled();

    getContactProfile.mockReturnValueOnce(of({ ...profile, firstName: 'Alix', revision: 4 }));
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
