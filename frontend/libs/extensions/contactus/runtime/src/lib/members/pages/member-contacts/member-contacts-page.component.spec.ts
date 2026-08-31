import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { MemberContactsPageComponent } from './member-contacts-page.component';
import { provideContactusMocks } from '../../../testing/test-utils';

describe('MemberContactsPage', () => {
  let component: MemberContactsPageComponent;
  let fixture: ComponentFixture<MemberContactsPageComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [MemberContactsPageComponent],
      providers: [provideContactusMocks()],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(MemberContactsPageComponent, {
        set: { imports: [], providers: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(MemberContactsPageComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
