import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';

import { ContactRelatedAsComponent } from './contact-related-as.component';

describe('ContactRelatedAsComponent', () => {
  let component: ContactRelatedAsComponent;
  let fixture: ComponentFixture<ContactRelatedAsComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ContactRelatedAsComponent],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(ContactRelatedAsComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(ContactRelatedAsComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
