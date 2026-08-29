import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { SpaceNavService } from '@sneat/space-services';
import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { MembersCardHeaderComponent } from './members-card-header.component';

describe('MembersCardHeaderComponent', () => {
  const templatePathFromLibraryRoot = resolve(
    process.cwd(),
    'src/lib/components/members-card-header/members-card-header.component.html',
  );
  const templatePath = existsSync(templatePathFromLibraryRoot)
    ? templatePathFromLibraryRoot
    : resolve(
        process.cwd(),
        'libs/extensions/contactus/ui/src/lib/components/members-card-header/members-card-header.component.html',
      );
  const template = readFileSync(templatePath, 'utf8');
  let component: MembersCardHeaderComponent;
  let fixture: ComponentFixture<MembersCardHeaderComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [MembersCardHeaderComponent],
      providers: [
        {
          provide: SpaceNavService,
          useValue: { navigateForwardToSpacePage: vi.fn() },
        },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    })
      .overrideComponent(MembersCardHeaderComponent, {
        set: { imports: [], template: '' },
      })
      .compileComponents();
  });

  beforeEach(async () => {
    fixture = TestBed.createComponent(MembersCardHeaderComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('$space', { id: 'test-space' });
    fixture.componentRef.setInput('$contactusSpace', {
      id: 'test-space',
      dbo: null,
    });
    fixture.detectChanges();
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  it('uses the shared header background without an Ionic bottom line', () => {
    expect(template).toContain('color="header"');
    expect(template).toContain('class="sneat-card-header');
    expect(template).toContain('lines="none"');
    expect(template).not.toContain('lines="full"');
  });
});
