import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CONTACT_SERVICE } from '@sneat/extension-contactus-contract';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { ErrorLogger } from '@sneat/core';
import { ClassName } from '@sneat/ui';

import { ContactPhonesComponent } from './contact-phones.component';

describe('ContactPhonesComponent', () => {
  let component: ContactPhonesComponent;
  let fixture: ComponentFixture<ContactPhonesComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ContactPhonesComponent],
      providers: [
        { provide: ClassName, useValue: 'ContactPhonesComponent' },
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
      .overrideComponent(ContactPhonesComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(ContactPhonesComponent);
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
