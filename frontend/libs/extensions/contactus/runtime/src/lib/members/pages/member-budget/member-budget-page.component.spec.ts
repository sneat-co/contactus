import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { MemberBudgetPageComponent } from './member-budget-page.component';
import { provideContactusMocks } from '../../../testing/test-utils';

describe('MemberBudgetPage', () => {
  let component: MemberBudgetPageComponent;
  let fixture: ComponentFixture<MemberBudgetPageComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [MemberBudgetPageComponent],
      providers: [provideContactusMocks()],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(MemberBudgetPageComponent, {
        set: { imports: [], providers: [] },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(MemberBudgetPageComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
