import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CONTACT_SERVICE } from '@sneat/extension-contactus-contract';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ErrorLogger } from '@sneat/core';
import { CONTACT_ROLES_BY_TYPE } from '@sneat/app';

import { ContactRolesInputComponent } from './contact-roles-input.component';

describe('ContactRolesInputComponent', () => {
  let component: ContactRolesInputComponent;
  let fixture: ComponentFixture<ContactRolesInputComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ContactRolesInputComponent],
      providers: [
        {
          provide: ErrorLogger,
          useValue: {
            logError: vi.fn(),
            logErrorHandler: vi.fn(() => vi.fn()),
          },
        },
        { provide: CONTACT_SERVICE, useValue: {} },
        { provide: CONTACT_ROLES_BY_TYPE, useValue: {} },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(ContactRolesInputComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(ContactRolesInputComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
