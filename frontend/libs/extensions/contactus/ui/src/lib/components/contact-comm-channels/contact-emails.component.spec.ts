import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CONTACT_SERVICE } from '@sneat/extension-contactus-contract';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ErrorLogger } from '@sneat/core';
import { ClassName } from '@sneat/ui';

import { ContactEmailsComponent } from './contact-emails.component';

describe('ContactEmailsComponent', () => {
  let component: ContactEmailsComponent;
  let fixture: ComponentFixture<ContactEmailsComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ContactEmailsComponent],
      providers: [
        { provide: ClassName, useValue: 'ContactEmailsComponent' },
        {
          provide: ErrorLogger,
          useValue: {
            logError: vi.fn(),
            logErrorHandler: vi.fn(() => vi.fn()),
          },
        },
        {
          provide: CONTACT_SERVICE,
          useValue: { addContactCommChannel: vi.fn() },
        },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(ContactEmailsComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(ContactEmailsComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('$contact', {
      id: 'test',
      space: { id: 'test-space' },
      dbo: {},
    });
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
