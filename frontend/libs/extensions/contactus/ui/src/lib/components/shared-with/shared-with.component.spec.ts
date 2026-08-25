import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';

import { SharedWithComponent } from './shared-with.component';

describe('SharedWithComponent', () => {
  let component: SharedWithComponent;
  let fixture: ComponentFixture<SharedWithComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [SharedWithComponent],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(SharedWithComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(SharedWithComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
