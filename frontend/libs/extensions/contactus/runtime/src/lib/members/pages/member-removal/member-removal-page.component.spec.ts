import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { MemberRemovalPageComponent } from './member-removal-page.component';
import { provideContactusMocks } from '../../../testing/test-utils';

describe('MemberRemovalPage', () => {
  let component: MemberRemovalPageComponent;
  let fixture: ComponentFixture<MemberRemovalPageComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [MemberRemovalPageComponent],
      providers: [provideContactusMocks()],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(MemberRemovalPageComponent, {
        set: { imports: [], providers: [] },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(MemberRemovalPageComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
