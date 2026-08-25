import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { MemberDocumentsPageComponent } from './member-documents-page.component';
import { provideContactusMocks } from '../../../testing/test-utils';

describe('MemberDocumentsPage', () => {
  let component: MemberDocumentsPageComponent;
  let fixture: ComponentFixture<MemberDocumentsPageComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [MemberDocumentsPageComponent],
      providers: [provideContactusMocks()],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(MemberDocumentsPageComponent, {
        set: { imports: [], providers: [] },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(MemberDocumentsPageComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
