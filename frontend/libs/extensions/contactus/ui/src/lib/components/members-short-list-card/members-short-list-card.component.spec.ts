import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';

import { MembersShortListCardComponent } from './members-short-list-card.component';

describe('MembersShortListCardComponent', () => {
  let component: MembersShortListCardComponent;
  let fixture: ComponentFixture<MembersShortListCardComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [MembersShortListCardComponent],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(MembersShortListCardComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(MembersShortListCardComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('$space', { id: 'test-space' });
    fixture.componentRef.setInput('$contactusSpaceDbo', null);
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  it('preserves loading, unavailable, and loaded-empty states', () => {
    fixture.componentRef.setInput('$contactusSpaceDbo', undefined);
    fixture.detectChanges();

    expect(
      (
        component as unknown as {
          $spaceContacts: () => readonly unknown[] | undefined;
        }
      ).$spaceContacts(),
    ).toBeUndefined();

    fixture.componentRef.setInput('$contactusSpaceDbo', null);
    fixture.detectChanges();

    expect(
      (
        component as unknown as {
          $spaceContacts: () => readonly unknown[] | null | undefined;
        }
      ).$spaceContacts(),
    ).toBeNull();

    fixture.componentRef.setInput('$contactusSpaceDbo', { contacts: {} });
    fixture.detectChanges();

    expect(
      (
        component as unknown as {
          $spaceContacts: () => readonly unknown[] | null | undefined;
        }
      ).$spaceContacts(),
    ).toEqual([]);
  });
});
