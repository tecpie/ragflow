/*
 *  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
 *
 *  Licensed under the Apache License, Version 2.0 (the "License");
 *  you may not use this file except in compliance with the License.
 *  You may obtain a copy of the License at
 *
 *      http://www.apache.org/licenses/LICENSE-2.0
 *
 *  Unless required by applicable law or agreed to in writing, software
 *  distributed under the License is distributed on an "AS IS" BASIS,
 *  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 *  See the License for the specific language governing permissions and
 *  limitations under the License.
 */

import { PageFrame } from '@/components/page-frame';
import { SettingsFormLayout } from '@/components/settings-form-layout';
import { Button } from '@/components/ui/button';
import { Form } from '@/components/ui/form';
import { CompilationTemplateKind } from '@/constants/compilation';
import { ICompilationTemplateBuiltin } from '@/interfaces/database/compilation-template';
import { Plus } from 'lucide-react';
import {
  FormEvent,
  MouseEvent,
  useCallback,
  useEffect,
  useMemo,
  useState,
} from 'react';
import { useFieldArray, useWatch } from 'react-hook-form';
import { useTranslation } from 'react-i18next';

import { BlueprintSection } from './components/blueprint-section';
import { CompilationTemplateEditorSidebar } from './sidebar';
import { JsonPreview } from './components/json-preview';
import { TemplateConfiguration } from './components/template-configuration';
import { CompilationTemplateEditorView } from './constant';
import { CompilationTemplateGroupSaveResult } from './hooks/use-compilation-template-group-submit';
import { useEditNextCompilationTemplateGroup } from './hooks/use-edit-next-compilation-template-group';
import { buildConfigFromBuiltin } from './utils';

type CompilationTemplateGroupEditorProps = {
  id?: string;
  lockedTemplate?: ICompilationTemplateBuiltin;
  onSuccess: (result: CompilationTemplateGroupSaveResult) => void;
  onCancel: () => void;
  cancelText: string;
  sidebarCollapsed?: boolean;
  onSidebarCollapse?: () => void;
};

function unusedTemplateName(label: string, names: string[]) {
  if (!names.includes(label)) {
    return label;
  }
  let suffix = 2;
  while (names.includes(`${label}(${suffix})`)) {
    suffix += 1;
  }
  return `${label}(${suffix})`;
}

// Shared body of the edit-next route page and the create dialog: template tabs,
// secondary navigation, configuration/JSON content, and the cancel/save footer.
// The parent must give it a bounded-height flex column to fill.
export function CompilationTemplateGroupEditor({
  id,
  lockedTemplate,
  onSuccess,
  onCancel,
  cancelText,
  sidebarCollapsed = false,
  onSidebarCollapse,
}: CompilationTemplateGroupEditorProps) {
  const { t } = useTranslation();
  const { form, kindOptions, builtins, onSubmit, isLoading } =
    useEditNextCompilationTemplateGroup({
      id,
      lockedTemplate,
      onSuccess,
    });
  const { append, remove } = useFieldArray({
    control: form.control,
    name: 'templates',
    keyName: 'fieldId',
  });
  const templates = useWatch({ control: form.control, name: 'templates' });
  const templateList = templates ?? [];
  const [selectedTemplateIndex, setSelectedTemplateIndex] = useState(0);
  const [activeView, setActiveView] = useState(
    CompilationTemplateEditorView.Configuration,
  );
  const allFormValues = useWatch({ control: form.control });

  useEffect(() => {
    if (selectedTemplateIndex > templateList.length - 1) {
      setSelectedTemplateIndex(Math.max(0, templateList.length - 1));
    }
  }, [selectedTemplateIndex, templateList.length]);

  const selectedKind = templateList[selectedTemplateIndex]?.kind;
  const templateName = templateList[selectedTemplateIndex]?.name;
  const isArtifacts = selectedKind === CompilationTemplateKind.Artifacts;

  const usedKinds = new Set(
    templateList.map((item) => item.kind).filter((kind) => Boolean(kind)),
  );
  const hasWiki = usedKinds.has(CompilationTemplateKind.Artifacts);
  const hasOtherKind = templateList.some(
    (item) => item.kind && item.kind !== CompilationTemplateKind.Artifacts,
  );
  const nextKind = hasWiki
    ? undefined
    : kindOptions.find((option) => {
        if (usedKinds.has(option.value)) {
          return false;
        }
        if (
          hasOtherKind &&
          option.value === CompilationTemplateKind.Artifacts
        ) {
          return false;
        }
        return true;
      });

  const handleSave = useMemo(
    () => form.handleSubmit(onSubmit),
    [form, onSubmit],
  );

  const handleSubmit = useCallback(
    (event: FormEvent<HTMLFormElement>) => {
      event.stopPropagation();
      handleSave(event);
    },
    [handleSave],
  );

  const handleSelectTemplate = useCallback(
    (event: MouseEvent<HTMLButtonElement>) => {
      const index = Number(event.currentTarget.dataset.index);
      if (Number.isInteger(index)) {
        setSelectedTemplateIndex(index);
      }
    },
    [],
  );

  const handleAddTemplate = useCallback(() => {
    if (!nextKind) {
      return;
    }
    const builtin = builtins.find((item) => item.kind === nextKind.value);
    if (!builtin) {
      return;
    }
    const current = form.getValues('templates') ?? [];
    append({
      name: unusedTemplateName(
        nextKind.label,
        current.map((item) => item.name),
      ),
      description: '',
      kind: nextKind.value,
      config: buildConfigFromBuiltin(builtin, nextKind.value),
    });
    setSelectedTemplateIndex(current.length);
  }, [append, builtins, form, nextKind]);

  const handleRemoveTemplate = useCallback(() => {
    const current = form.getValues('templates') ?? [];
    if (current.length <= 1) {
      return;
    }
    const nextIndex =
      selectedTemplateIndex >= current.length - 1
        ? selectedTemplateIndex - 1
        : selectedTemplateIndex;
    remove(selectedTemplateIndex);
    setSelectedTemplateIndex(nextIndex);
  }, [form, remove, selectedTemplateIndex]);

  return (
    <Form {...form}>
      <form className="flex-1 min-h-0 flex flex-col" onSubmit={handleSubmit}>
        <div className="shrink-0 px-5 py-3 border-b border-border-button flex items-center gap-2 flex-wrap">
          {templateList.map((template, index) => (
            <Button
              key={template.id || `${template.kind}-${index}`}
              type="button"
              size="sm"
              variant={index === selectedTemplateIndex ? 'default' : 'outline'}
              data-index={index}
              onClick={handleSelectTemplate}
            >
              {template.name?.trim() ||
                kindOptions.find((option) => option.value === template.kind)
                  ?.label ||
                String(index + 1)}
            </Button>
          ))}
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={!nextKind}
            onClick={handleAddTemplate}
          >
            <Plus />
            {t('common.add')}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="danger"
            className="ml-auto"
            disabled={templateList.length <= 1}
            onClick={handleRemoveTemplate}
          >
            {t('common.remove')}
          </Button>
        </div>

        <div className="flex min-h-0 flex-1">
          {!sidebarCollapsed && (
            <CompilationTemplateEditorSidebar
              activeView={activeView}
              templateName={templateName}
              onViewChange={setActiveView}
              onCollapse={onSidebarCollapse}
            />
          )}

          <section className="min-h-0 min-w-0 flex-1 pt-3">
            <PageFrame>
              <SettingsFormLayout
                actions={
                  <>
                    <Button type="button" variant="outline" onClick={onCancel}>
                      {cancelText}
                    </Button>
                    <Button type="submit" loading={isLoading}>
                      {t('common.save')}
                    </Button>
                  </>
                }
              >
                {activeView === CompilationTemplateEditorView.Json ? (
                  <JsonPreview value={allFormValues} />
                ) : (
                  <TemplateConfiguration
                    key={selectedTemplateIndex}
                    form={form}
                    builtins={builtins}
                    kindOptions={kindOptions}
                    selectedTemplateIndex={selectedTemplateIndex}
                    templateSelectionDisabled={Boolean(lockedTemplate)}
                  >
                    {isArtifacts && (
                      <BlueprintSection
                        form={form}
                        selectedTemplateIndex={selectedTemplateIndex}
                        builtins={builtins}
                      />
                    )}
                  </TemplateConfiguration>
                )}
              </SettingsFormLayout>
            </PageFrame>
          </section>
        </div>
      </form>
    </Form>
  );
}
