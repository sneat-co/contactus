import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';

import { ContactRoleBadgesComponent } from './contact-role-badges.component';

describe('ContactRoleBadgesComponent', () => {
  let component: ContactRoleBadgesComponent;
  let fixture: ComponentFixture<ContactRoleBadgesComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ContactRoleBadgesComponent],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(ContactRoleBadgesComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(ContactRoleBadgesComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
